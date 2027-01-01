package main

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type fieldKind int

const (
	kindString fieldKind = iota
	kindInt
	kindBool
	kindFloat
	kindListString
	kindSetString
	kindMapInt
	kindMapString
	kindListObject
	kindSetObject
)

type attrSpec struct {
	tf                 string
	json               string
	kind               fieldKind
	reqFlag            bool
	optFlag            bool
	compFlag           bool
	replaceFlag        bool
	sensFlag           bool
	writeOnlyFlag      bool
	noSend             bool
	noCreate           bool
	noUpdate           bool
	noSet              bool
	clearIfMissingFlag bool
	lowerFlag          bool
	objFlag            bool
	description        string
	deprecatedMsg      string
	conflicts          []string
	exactlyOne         []string
	defVal             any
	maxItems           int
	elemFields         []attrSpec
	validate           schema.SchemaValidateFunc
	stateFunc          schema.SchemaStateFunc
}

func field(kind fieldKind, name string) attrSpec {
	return attrSpec{tf: name, kind: kind}
}

func idAttr() attrSpec {
	return field(kindString, "id").computed().desc("LatticeVE resource UUID.")
}

func (a attrSpec) required() attrSpec  { a.reqFlag = true; return a }
func (a attrSpec) optional() attrSpec  { a.optFlag = true; return a }
func (a attrSpec) computed() attrSpec  { a.compFlag = true; return a }
func (a attrSpec) forceNew() attrSpec  { a.replaceFlag = true; return a }
func (a attrSpec) sensitive() attrSpec { a.sensFlag = true; return a }
func (a attrSpec) writeOnly() attrSpec {
	a.sensFlag = true
	a.writeOnlyFlag = true
	return a
}
func (a attrSpec) desc(s string) attrSpec {
	a.description = s
	return a
}
func (a attrSpec) deprecated(s string) attrSpec {
	a.deprecatedMsg = s
	return a
}
func (a attrSpec) conflictsWith(keys ...string) attrSpec {
	a.conflicts = keys
	return a
}
func (a attrSpec) exactlyOneOf(keys ...string) attrSpec {
	a.exactlyOne = keys
	return a
}
func (a attrSpec) jsonName(name string) attrSpec { a.json = name; return a }
func (a attrSpec) defaultVal(v any) attrSpec     { a.defVal = v; return a }
func (a attrSpec) max(n int) attrSpec            { a.maxItems = n; return a }
func (a attrSpec) singleObject() attrSpec        { a.objFlag = true; return a }
func (a attrSpec) elem(fields ...attrSpec) attrSpec {
	a.elemFields = fields
	return a
}
func (a attrSpec) validateWith(fn schema.SchemaValidateFunc) attrSpec {
	a.validate = fn
	return a
}
func (a attrSpec) inputOnly() attrSpec      { a.noSet = true; return a }
func (a attrSpec) clearIfMissing() attrSpec { a.clearIfMissingFlag = true; return a }
func (a attrSpec) normalizeLower() attrSpec { a.lowerFlag = true; return a }
func (a attrSpec) normalizeWith(fn func(string) string) attrSpec {
	a.stateFunc = func(v any) string {
		return fn(toString(v))
	}
	return a
}

// normalizeTrimSpace mirrors the backend's strings.TrimSpace canonicalization.
func normalizeTrimSpace(value string) string { return strings.TrimSpace(value) }

// normalizeTrimLower mirrors the backend's strings.ToLower(strings.TrimSpace(...)).
func normalizeTrimLower(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

// normalizeS3Endpoint mirrors validateS3Endpoint's canonical form.
func normalizeS3Endpoint(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

// normalizeS3Prefix mirrors validateBackupTargetFields's S3 prefix canonical form.
func normalizeS3Prefix(value string) string {
	return strings.Trim(strings.TrimSpace(value), "/")
}

// normalizeCleanAbsPath mirrors validateCleanAbsPath's canonical form.
func normalizeCleanAbsPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return path.Clean(value)
}
func (a attrSpec) notSent() attrSpec    { a.noSend = true; return a }
func (a attrSpec) skipCreate() attrSpec { a.noCreate = true; return a }
func (a attrSpec) skipUpdate() attrSpec { a.noUpdate = true; return a }

func (a attrSpec) jsonField() string {
	if a.json != "" {
		return a.json
	}
	return a.tf
}

func schemaType(kind fieldKind) schema.ValueType {
	switch kind {
	case kindInt:
		return schema.TypeInt
	case kindBool:
		return schema.TypeBool
	case kindFloat:
		return schema.TypeFloat
	case kindListString, kindListObject:
		return schema.TypeList
	case kindSetString, kindSetObject:
		return schema.TypeSet
	case kindMapInt, kindMapString:
		return schema.TypeMap
	default:
		return schema.TypeString
	}
}

func buildSchema(attrs []attrSpec) map[string]*schema.Schema {
	out := make(map[string]*schema.Schema, len(attrs))
	for _, a := range attrs {
		s := &schema.Schema{
			Type:          schemaType(a.kind),
			Required:      a.reqFlag,
			Optional:      a.optFlag,
			Computed:      a.compFlag,
			ForceNew:      a.replaceFlag,
			Sensitive:     a.sensFlag,
			WriteOnly:     a.writeOnlyFlag,
			Description:   a.description,
			Deprecated:    a.deprecatedMsg,
			ConflictsWith: a.conflicts,
			ExactlyOneOf:  a.exactlyOne,
		}
		if a.defVal != nil {
			s.Default = a.defVal
		}
		if a.maxItems > 0 {
			s.MaxItems = a.maxItems
		}
		if a.validate != nil {
			s.ValidateFunc = a.validate
		}
		if a.stateFunc != nil {
			s.StateFunc = a.stateFunc
		} else if a.lowerFlag {
			s.StateFunc = func(v any) string {
				str, _ := v.(string)
				return strings.ToLower(strings.TrimSpace(str))
			}
		}
		switch a.kind {
		case kindListString, kindSetString:
			s.Elem = &schema.Schema{Type: schema.TypeString}
		case kindMapInt:
			s.Elem = &schema.Schema{Type: schema.TypeInt}
		case kindMapString:
			s.Elem = &schema.Schema{Type: schema.TypeString}
		case kindListObject, kindSetObject:
			s.Elem = &schema.Resource{Schema: buildSchema(a.elemFields)}
		}
		out[a.tf] = s
	}
	return out
}

func toStringSet(value any) *schema.Set {
	if set, ok := value.(*schema.Set); ok && set != nil {
		return set
	}
	return schema.NewSet(schema.HashString, toSlice(value))
}

func toSlice(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	case []map[string]any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	case *schema.Set:
		return v.List()
	default:
		return nil
	}
}

func coerceValue(value any, s *schema.Schema) (any, error) {
	if value == nil {
		return nil, nil
	}
	switch s.Type {
	case schema.TypeString:
		return toString(value), nil
	case schema.TypeInt:
		number, err := toInt64(value)
		if err != nil {
			return nil, err
		}
		return int(number), nil
	case schema.TypeBool:
		return toBool(value)
	case schema.TypeFloat:
		return toFloat64(value)
	case schema.TypeList, schema.TypeSet:
		items := toSlice(value)
		if elem, ok := s.Elem.(*schema.Resource); ok && elem != nil {
			out := make([]any, 0, len(items))
			for _, item := range items {
				raw, ok := item.(map[string]any)
				if !ok {
					continue
				}
				nested := make(map[string]any, len(elem.Schema))
				for name, child := range elem.Schema {
					if child.WriteOnly {
						continue
					}
					childValue, ok := raw[name]
					if !ok || childValue == nil {
						continue
					}
					coerced, err := coerceValue(childValue, child)
					if err != nil {
						return nil, fmt.Errorf("%s: %w", name, err)
					}
					nested[name] = coerced
				}
				out = append(out, nested)
			}
			return out, nil
		}
		if elem, ok := s.Elem.(*schema.Schema); ok && elem != nil {
			out := make([]any, 0, len(items))
			for _, item := range items {
				coerced, err := coerceValue(item, elem)
				if err != nil {
					return nil, err
				}
				out = append(out, coerced)
			}
			return out, nil
		}
		return items, nil
	case schema.TypeMap:
		raw, ok := value.(map[string]any)
		if !ok {
			return value, nil
		}
		out := make(map[string]any, len(raw))
		elem, _ := s.Elem.(*schema.Schema)
		for key, item := range raw {
			if elem != nil {
				coerced, err := coerceValue(item, elem)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", key, err)
				}
				out[key] = coerced
			} else {
				out[key] = item
			}
		}
		return out, nil
	default:
		return value, nil
	}
}

func setAttrs(d *schema.ResourceData, attrs []attrSpec, item map[string]any) error {
	return setAttrsWithExtras(d, attrs, item, nil)
}

func setAttrsWithExtras(d *schema.ResourceData, attrs []attrSpec, item map[string]any, preserveMissing map[string]bool) error {
	schemaMap := buildSchema(attrs)
	for _, a := range attrs {
		if a.noSet || a.writeOnlyFlag {
			continue
		}
		raw, ok := item[a.jsonField()]
		if !ok || raw == nil {
			if (a.compFlag && !a.optFlag && !preserveMissing[a.tf]) || a.clearIfMissingFlag {
				var zero any
				switch a.kind {
				case kindString:
					zero = ""
				case kindInt:
					zero = 0
				case kindFloat:
					zero = 0.0
				case kindBool:
					zero = false
				case kindMapString:
					zero = map[string]any{}
				case kindListObject, kindListString, kindSetString:
					zero = []any{}
				default:
					continue
				}
				if err := d.Set(a.tf, zero); err != nil {
					return fmt.Errorf("clear %s: %w", a.tf, err)
				}
			}
			continue
		}
		if a.objFlag {
			if obj, ok := raw.(map[string]any); ok {
				raw = []any{obj}
			}
		}
		coerced, err := coerceValue(raw, schemaMap[a.tf])
		if err != nil {
			return fmt.Errorf("set %s: %w", a.tf, err)
		}
		if err := d.Set(a.tf, coerced); err != nil {
			return fmt.Errorf("set %s: %w", a.tf, err)
		}
	}
	for _, a := range attrs {
		if a.noSet || !a.compFlag {
			continue
		}
		if a.kind != kindListString && a.kind != kindSetString && a.kind != kindListObject && a.kind != kindSetObject {
			continue
		}
		raw, ok := item[a.jsonField()]
		if a.optFlag && (!ok || raw != nil) {
			continue
		}
		if !a.optFlag && ok && raw != nil {
			continue
		}
		if err := d.Set(a.tf, []any{}); err != nil {
			return fmt.Errorf("set empty %s: %w", a.tf, err)
		}
	}
	return nil
}

func setOneAttr(d *schema.ResourceData, attrs []attrSpec, name string, raw any) error {
	for _, a := range attrs {
		if a.tf != name {
			continue
		}
		if a.noSet || a.writeOnlyFlag || raw == nil {
			return nil
		}
		if a.objFlag {
			if obj, ok := raw.(map[string]any); ok {
				raw = []any{obj}
			}
		}
		schemaMap := buildSchema(attrs)
		coerced, err := coerceValue(raw, schemaMap[a.tf])
		if err != nil {
			return fmt.Errorf("set %s: %w", a.tf, err)
		}
		return d.Set(a.tf, coerced)
	}
	return nil
}

func isEmptyOptionalValue(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case []string:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	case *schema.Set:
		return v.Len() == 0
	default:
		return false
	}
}

func rawConfigAttr(d *schema.ResourceData, name string) (cty.Value, bool) {
	return rawConfigValueAttr(d.GetRawConfig(), name)
}

func rawConfigValueAttr(raw cty.Value, name string) (cty.Value, bool) {
	if raw.IsNull() || !raw.IsKnown() || !raw.Type().IsObjectType() || !raw.Type().HasAttribute(name) {
		return cty.NilVal, false
	}
	value := raw.GetAttr(name)
	if value.IsNull() || !value.IsKnown() {
		return cty.NilVal, false
	}
	return value, true
}

// rawConfigAttrSet reports whether name is explicitly present in the raw
// configuration. The second result is false when raw configuration is not
// available (for example with legacy test helpers).
func rawConfigAttrSet(raw cty.Value, name string) (set bool, available bool) {
	if raw.IsNull() || !raw.IsKnown() || !raw.Type().IsObjectType() {
		return false, false
	}
	if !raw.Type().HasAttribute(name) {
		return false, true
	}
	value := raw.GetAttr(name)
	if !value.IsKnown() || value.IsNull() {
		return false, true
	}
	if value.Type() == cty.String {
		return strings.TrimSpace(value.AsString()) != "", true
	}
	if value.CanIterateElements() {
		return value.LengthInt() > 0, true
	}
	return true, true
}

// rawConfigGetter is implemented by both ResourceData and ResourceDiff.
type rawConfigGetter interface {
	Get(string) any
	GetRawConfig() cty.Value
}

// attrExplicitlyConfigured reports whether an attribute is set in raw config.
// When raw config is unavailable (legacy tests), it falls back to inspecting
// the ResourceData value.
func attrExplicitlyConfigured(d rawConfigGetter, name string) bool {
	if set, available := rawConfigAttrSet(d.GetRawConfig(), name); available {
		return set
	}
	switch value := d.Get(name).(type) {
	case string:
		return strings.TrimSpace(value) != ""
	case bool:
		return value
	case int:
		return value != 0
	case int64:
		return value != 0
	case float64:
		return value != 0
	case []any:
		return len(value) > 0
	case []string:
		return len(value) > 0
	case map[string]any:
		return len(value) > 0
	case *schema.Set:
		return value != nil && value.Len() > 0
	default:
		return false
	}
}

func rawConfigString(d *schema.ResourceData, name string) (string, bool) {
	value, ok := rawConfigAttr(d, name)
	if !ok || value.Type() != cty.String {
		return "", false
	}
	return value.AsString(), true
}

func rawConfigStringChild(value cty.Value, name string) (string, bool) {
	if value.IsNull() || !value.IsKnown() || !value.Type().IsObjectType() || !value.Type().HasAttribute(name) {
		return "", false
	}
	child := value.GetAttr(name)
	if child.IsNull() || !child.IsKnown() || child.Type() != cty.String {
		return "", false
	}
	return child.AsString(), true
}

func rawConfigHasBlock(d *schema.ResourceData, name string) bool {
	value, ok := rawConfigAttr(d, name)
	if !ok || !value.CanIterateElements() {
		return false
	}
	return value.LengthInt() > 0
}

// overlayWriteOnlyNested merges nested write-only values from RawConfig into
// the legacy ResourceData representation, which intentionally omits them.
func overlayWriteOnlyNested(d *schema.ResourceData, fieldName string, elem *schema.Resource, raw any) any {
	items := toSlice(raw)
	out := make([]any, 0, len(items))
	for _, item := range items {
		if object, ok := item.(map[string]any); ok {
			copied := make(map[string]any, len(object))
			for key, value := range object {
				copied[key] = value
			}
			out = append(out, copied)
		} else {
			out = append(out, item)
		}
	}
	configValue, ok := rawConfigAttr(d, fieldName)
	if !ok || !configValue.CanIterateElements() {
		return out
	}
	for index, configItem := range configValue.AsValueSlice() {
		for len(out) <= index {
			out = append(out, map[string]any{})
		}
		object, ok := out[index].(map[string]any)
		if !ok {
			object = map[string]any{}
			out[index] = object
		}
		for name, child := range elem.Schema {
			if !child.WriteOnly {
				continue
			}
			if value, ok := rawConfigStringChild(configItem, name); ok {
				object[name] = value
			}
		}
	}
	return out
}

func writeOnlyString(d *schema.ResourceData, name string) (string, bool) {
	if value, ok := rawConfigString(d, name); ok {
		return value, true
	}
	// TestResourceDataRaw and older protocol paths do not provide RawConfig.
	if value, ok := d.GetOkExists(name); ok {
		return toString(value), true
	}
	return "", false
}

func cleanNestedValue(value any, elem *schema.Resource) any {
	if elem == nil {
		return value
	}
	items := toSlice(value)
	out := make([]any, 0, len(items))
	for _, item := range items {
		raw, ok := item.(map[string]any)
		if !ok {
			continue
		}
		nested := make(map[string]any)
		for name, child := range elem.Schema {
			childValue, ok := raw[name]
			if !ok || childValue == nil {
				continue
			}
			if child.Computed && !child.Optional {
				continue
			}
			if child.Optional && isEmptyOptionalValue(childValue) {
				continue
			}
			if nestedElem, ok := child.Elem.(*schema.Resource); ok && nestedElem != nil {
				nested[name] = cleanNestedValue(childValue, nestedElem)
			} else if set, ok := childValue.(*schema.Set); ok {
				nested[name] = set.List()
			} else {
				nested[name] = childValue
			}
		}
		out = append(out, nested)
	}
	return out
}

func buildPayload(d *schema.ResourceData, attrs []attrSpec) (map[string]any, error) {
	schemaMap := buildSchema(attrs)
	out := make(map[string]any)
	for _, a := range attrs {
		if a.tf == "id" || a.noSend || a.noCreate || (a.compFlag && !a.optFlag) {
			continue
		}
		var raw any
		var ok bool
		if a.writeOnlyFlag {
			var value string
			value, ok = writeOnlyString(d, a.tf)
			raw = value
		} else {
			raw, ok = d.GetOkExists(a.tf)
			if !ok && (a.kind == kindListObject || a.kind == kindSetObject) && rawConfigHasBlock(d, a.tf) {
				raw, ok = []any{}, true
			}
		}
		if !ok {
			continue
		}
		if a.optFlag && isEmptyOptionalValue(raw) {
			continue
		}
		if a.kind == kindListObject || a.kind == kindSetObject {
			if elem, ok := schemaMap[a.tf].Elem.(*schema.Resource); ok {
				raw = overlayWriteOnlyNested(d, a.tf, elem, raw)
				raw = cleanNestedValue(raw, elem)
			}
			if a.objFlag {
				if items := toSlice(raw); len(items) > 0 {
					raw = items[0]
				}
			}
		} else if a.kind == kindSetString {
			raw = toSlice(raw)
		}
		raw = applySchemaStateFunc(schemaMap[a.tf], raw)
		out[a.jsonField()] = raw
	}
	return out, nil
}

func applySchemaStateFunc(s *schema.Schema, raw any) any {
	if s == nil || s.StateFunc == nil {
		return raw
	}
	if value, ok := raw.(string); ok {
		return s.StateFunc(value)
	}
	return raw
}

func buildUpdatePayload(d *schema.ResourceData, cfg resourceConfig) (map[string]any, error) {
	schemaMap := buildSchema(cfg.attrs)
	allowed := make(map[string]bool)
	for _, name := range cfg.updateFields {
		allowed[name] = true
	}
	out := make(map[string]any)
	for _, a := range cfg.attrs {
		if a.tf == "id" || a.noSend || a.noUpdate || a.replaceFlag || (a.compFlag && !a.optFlag) {
			continue
		}
		if len(allowed) > 0 && !allowed[a.tf] {
			continue
		}
		var raw any
		if a.writeOnlyFlag {
			value, ok := writeOnlyString(d, a.tf)
			if !ok {
				continue
			}
			raw = value
		} else {
			if !d.HasChange(a.tf) {
				continue
			}
			raw = d.Get(a.tf)
		}
		if a.kind == kindListObject || a.kind == kindSetObject {
			if elem, ok := schemaMap[a.tf].Elem.(*schema.Resource); ok {
				raw = overlayWriteOnlyNested(d, a.tf, elem, raw)
				raw = cleanNestedValue(raw, elem)
			}
			if a.objFlag {
				if items := toSlice(raw); len(items) > 0 {
					raw = items[0]
				}
			}
		} else if a.kind == kindSetString {
			raw = toSlice(raw)
		}
		raw = applySchemaStateFunc(schemaMap[a.tf], raw)
		out[a.jsonField()] = raw
	}
	return out, nil
}

type resourceConfig struct {
	description      string
	attrs            []attrSpec
	createPath       func(*schema.ResourceData) string
	createWrapper    string
	createIdempotent bool
	createExtras     map[string]string
	preCreate        func(context.Context, *schema.ResourceData, *Client) error
	createCustom     func(context.Context, *schema.ResourceData, *Client) error
	postCreate       func(context.Context, *schema.ResourceData, *Client, map[string]any, map[string]any) error

	readPath    func(*schema.ResourceData) string
	readWrapper string
	readSingle  bool
	readCustom  func(context.Context, *schema.ResourceData, *Client) (bool, error)
	afterRead   func(context.Context, *schema.ResourceData, *Client, map[string]any) error

	updatePath    func(*schema.ResourceData) string
	updateMethod  string
	updateWrapper string
	updateFields  []string
	updateCustom  func(context.Context, *schema.ResourceData, *Client) error

	deletePath   func(*schema.ResourceData) string
	deleteNoop   bool
	waitDelete   bool
	deleteCustom func(context.Context, *schema.ResourceData, *Client) error

	importFields []string
	importCustom func(context.Context, *schema.ResourceData, any) ([]*schema.ResourceData, error)
	timeouts     *schema.ResourceTimeout
}

func newResource(cfg resourceConfig) *schema.Resource {
	r := &schema.Resource{
		Description:   cfg.description,
		Schema:        buildSchema(cfg.attrs),
		CreateContext: makeCreate(cfg),
		ReadContext:   makeRead(cfg),
		DeleteContext: makeDelete(cfg),
	}
	if cfg.timeouts != nil {
		r.Timeouts = cfg.timeouts
	}
	if cfg.updatePath != nil || cfg.updateCustom != nil {
		r.UpdateContext = makeUpdate(cfg)
	}
	switch {
	case cfg.importCustom != nil:
		r.Importer = &schema.ResourceImporter{StateContext: cfg.importCustom}
	case len(cfg.importFields) > 0:
		r.Importer = &schema.ResourceImporter{StateContext: makeImport(cfg)}
	default:
		r.Importer = &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext}
	}
	return r
}

func makeCreate(cfg resourceConfig) schema.CreateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		if cfg.preCreate != nil {
			if err := cfg.preCreate(ctx, d, client); err != nil {
				return diag.FromErr(err)
			}
		}
		if cfg.createCustom != nil {
			if err := cfg.createCustom(ctx, d, client); err != nil {
				if prevID := d.Id(); prevID != "" && (cfg.readPath != nil || cfg.readCustom != nil) {
					_ = makeRead(cfg)(ctx, d, meta)
					if d.Id() == "" {
						d.SetId(prevID)
					}
				}
				return diag.FromErr(err)
			}
			if cfg.readPath != nil || cfg.readCustom != nil {
				return makeRead(cfg)(ctx, d, meta)
			}
			return nil
		}
		if cfg.createPath == nil {
			return diag.Errorf("create is not supported for this resource")
		}
		payload, err := buildPayload(d, cfg.attrs)
		if err != nil {
			return diag.FromErr(err)
		}
		headers := map[string]string{}
		if cfg.createIdempotent {
			key, err := newIdempotencyKey()
			if err != nil {
				return diag.FromErr(err)
			}
			headers["Idempotency-Key"] = key
		}
		data, err := client.Post(ctx, cfg.createPath(d), payload, headers)
		if err != nil {
			return diag.FromErr(err)
		}
		obj, err := unwrapObject(data, cfg.createWrapper)
		if err != nil {
			return diag.FromErr(err)
		}
		id, err := requireResourceID(obj, cfg.createWrapper)
		if err != nil {
			return diag.FromErr(err)
		}
		d.SetId(id)
		if err := setAttrs(d, cfg.attrs, obj); err != nil {
			return diag.FromErr(err)
		}
		for responseKey, tfName := range cfg.createExtras {
			if value, ok := data[responseKey]; ok {
				if err := setOneAttr(d, cfg.attrs, tfName, value); err != nil {
					return diag.FromErr(err)
				}
			}
		}
		if cfg.postCreate != nil {
			if err := cfg.postCreate(ctx, d, client, data, payload); err != nil {
				return diag.FromErr(err)
			}
		}
		if cfg.readPath != nil || cfg.readCustom != nil {
			return makeRead(cfg)(ctx, d, meta)
		}
		return nil
	}
}

func makeRead(cfg resourceConfig) schema.ReadContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		if cfg.readCustom != nil {
			found, err := cfg.readCustom(ctx, d, client)
			if err != nil {
				return diag.FromErr(err)
			}
			if !found {
				d.SetId("")
			}
			return nil
		}
		if cfg.readPath == nil {
			return nil
		}
		data, err := client.Get(ctx, cfg.readPath(d), nil)
		if err != nil {
			if isNotFound(err) {
				d.SetId("")
				return nil
			}
			return diag.FromErr(err)
		}
		var obj map[string]any
		if cfg.readSingle {
			obj, err = unwrapObject(data, cfg.readWrapper)
			if err != nil {
				return diag.FromErr(err)
			}
		} else {
			items, listErr := listItems(data, cfg.readWrapper)
			if listErr != nil {
				return diag.FromErr(listErr)
			}
			obj = findByID(items, d.Id())
		}
		if obj == nil {
			d.SetId("")
			return nil
		}
		if err := setAttrsWithExtras(d, cfg.attrs, obj, preserveExtrasMap(cfg.createExtras)); err != nil {
			return diag.FromErr(err)
		}
		if cfg.afterRead != nil {
			if err := cfg.afterRead(ctx, d, client, obj); err != nil {
				return diag.FromErr(err)
			}
		}
		return nil
	}
}

func makeUpdate(cfg resourceConfig) schema.UpdateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		if cfg.updateCustom != nil {
			if err := cfg.updateCustom(ctx, d, client); err != nil {
				if cfg.readPath != nil || cfg.readCustom != nil {
					_ = makeRead(cfg)(ctx, d, meta)
				}
				return diag.FromErr(err)
			}
			return makeRead(cfg)(ctx, d, meta)
		}
		if cfg.updatePath == nil {
			return diag.Errorf("update is not supported for this resource")
		}
		payload, err := buildUpdatePayload(d, cfg)
		if err != nil {
			return diag.FromErr(err)
		}
		if len(payload) > 0 {
			method := cfg.updateMethod
			if method == "" {
				method = "POST"
			}
			data, err := client.Send(ctx, method, cfg.updatePath(d), payload)
			if err != nil {
				return diag.FromErr(err)
			}
			if cfg.updateWrapper != "" {
				obj, err := unwrapObject(data, cfg.updateWrapper)
				if err != nil {
					return diag.FromErr(err)
				}
				if err := setAttrsWithExtras(d, cfg.attrs, obj, preserveExtrasMap(cfg.createExtras)); err != nil {
					return diag.FromErr(err)
				}
			}
		}
		return makeRead(cfg)(ctx, d, meta)
	}
}

func preserveExtrasMap(extras map[string]string) map[string]bool {
	if len(extras) == 0 {
		return nil
	}
	m := make(map[string]bool, len(extras))
	for _, tfName := range extras {
		m[tfName] = true
	}
	return m
}

func makeDelete(cfg resourceConfig) schema.DeleteContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		if cfg.deleteNoop {
			d.SetId("")
			return diag.Diagnostics{{
				Severity: diag.Warning,
				Summary:  "Resource removed from state only",
				Detail:   "The LatticeVE API does not expose a delete operation for this resource. It remains in the controller and must be removed manually if needed.",
			}}
		}
		if cfg.deleteCustom != nil {
			if err := cfg.deleteCustom(ctx, d, client); err != nil {
				return diag.FromErr(err)
			}
			d.SetId("")
			return nil
		}
		if cfg.deletePath == nil {
			return diag.Errorf("delete is not supported for this resource")
		}
		if err := client.Delete(ctx, cfg.deletePath(d)); err != nil {
			if isNotFound(err) {
				d.SetId("")
				return nil
			}
			return diag.FromErr(err)
		}
		if cfg.waitDelete && cfg.readPath != nil {
			var waitErr error
			if cfg.readSingle {
				waitErr = waitForSingleDeletion(ctx, client, cfg.readPath(d), cfg.readWrapper, d.Id())
			} else {
				waitErr = waitForListedDeletion(ctx, client, cfg.readPath(d), cfg.readWrapper, d.Id())
			}
			if waitErr != nil {
				return diag.FromErr(waitErr)
			}
		}
		d.SetId("")
		return nil
	}
}

func makeImport(cfg resourceConfig) schema.StateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
		parts := strings.Split(d.Id(), "/")
		if len(parts) != len(cfg.importFields)+1 {
			return nil, fmt.Errorf("expected import ID in the form %s/<id>", strings.Join(cfg.importFields, "/"))
		}
		for i, name := range cfg.importFields {
			if err := d.Set(name, parts[i]); err != nil {
				return nil, err
			}
		}
		d.SetId(parts[len(parts)-1])
		return []*schema.ResourceData{d}, nil
	}
}
