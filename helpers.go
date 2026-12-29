package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func unwrapObject(data map[string]any, key string) (map[string]any, error) {
	if key == "" {
		return data, nil
	}
	value, ok := data[key]
	if !ok || value == nil {
		return nil, fmt.Errorf("response is missing %q", key)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("response %q is not an object", key)
	}
	return obj, nil
}

func listItems(data map[string]any, key string) ([]map[string]any, error) {
	value, ok := data[key]
	if !ok || value == nil {
		return nil, fmt.Errorf("response is missing list %q", key)
	}
	raw, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("response %q is not a list", key)
	}
	items := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		obj, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		items = append(items, obj)
	}
	return items, nil
}

func findByID(items []map[string]any, id string) map[string]any {
	for _, item := range items {
		if toString(item["id"]) == id {
			return item
		}
	}
	return nil
}

func toString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case bool:
		return strconv.FormatBool(v)
	default:
		if value == nil {
			return ""
		}
		return fmt.Sprint(value)
	}
}

func toInt64(value any) (int64, error) {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, nil
		}
		f, err := v.Float64()
		if err != nil {
			return 0, err
		}
		return int64(f), nil
	case float64:
		return int64(v), nil
	case float32:
		return int64(v), nil
	case int:
		return int64(v), nil
	case int64:
		return v, nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to integer", value)
	}
}

func toBool(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case string:
		return strconv.ParseBool(strings.TrimSpace(v))
	default:
		return false, fmt.Errorf("cannot convert %T to bool", value)
	}
}

func toFloat64(value any) (float64, error) {
	switch v := value.(type) {
	case json.Number:
		return v.Float64()
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float", value)
	}
}

func validUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func requireResourceID(obj map[string]any, resource string) (string, error) {
	id := toString(obj["id"])
	if id == "" {
		return "", fmt.Errorf("LatticeVE API response for %s did not include an id", resource)
	}
	if !validUUID(id) {
		return "", fmt.Errorf("LatticeVE API returned invalid %s id %q", resource, id)
	}
	return id, nil
}

func escapePathSegment(value string) string {
	// PathEscape leaves "." and ".." intact. Encode dots as well so a dynamic
	// value cannot become a traversal segment when a server normalizes paths.
	return strings.ReplaceAll(url.PathEscape(value), ".", "%2E")
}

func pathTemplate(template string) func(*schema.ResourceData) string {
	return func(d *schema.ResourceData) string {
		return resolvePath(template, d)
	}
}

// resolvePath replaces `{field}` placeholders with escaped values from Terraform state.
func resolvePath(template string, d *schema.ResourceData) string {
	var out strings.Builder
	for {
		start := strings.IndexByte(template, '{')
		if start < 0 {
			out.WriteString(template)
			break
		}
		end := strings.IndexByte(template[start:], '}')
		if end < 0 {
			out.WriteString(template)
			break
		}
		end += start
		out.WriteString(template[:start])
		name := template[start+1 : end]
		var value string
		if name == "id" {
			value = d.Id()
		} else {
			value = toString(d.Get(name))
		}
		out.WriteString(escapePathSegment(value))
		template = template[end+1:]
	}
	return out.String()
}

func projectOrGlobalPath(globalTemplate, projectTemplate string) func(*schema.ResourceData) string {
	return func(d *schema.ResourceData) string {
		if value, ok := d.GetOk("project_id"); ok && toString(value) != "" {
			return resolvePath(projectTemplate, d)
		}
		return resolvePath(globalTemplate, d)
	}
}
