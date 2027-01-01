package main

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceVPCDNSRecord() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the VPC."),
		field(kindString, "vpc_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("VPC UUID containing the DNS record."),
		field(kindString, "hostname").required().forceNew().desc("DNS hostname (1-253 chars, RFC 1123 labels). Overrides auto-registered internal DNS records with the same hostname."),
		field(kindListString, "ip_addresses").required().forceNew().desc("One or more IPv4 or IPv6 addresses returned for this hostname (max 16)."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Last update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a custom internal DNS record served natively by OVN for all subnets in a LatticeVE VPC. Custom records override auto-generated `<vm>.<network>.internal`, `<vm>.<vpc>.internal`, `<lb>.<vpc>.internal`, and `<lb>.lb.<vpc>.internal` hostnames.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vpcs/{vpc_id}/dns-records"),
		createWrapper: "record",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vpcs/{vpc_id}/dns-records"),
		readWrapper:   "records",
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/vpcs/{vpc_id}/dns-records/{id}", d))
			if isNotFound(err) {
				return nil
			}
			return err
		},
		importFields: []string{"project_id", "vpc_id"},
	})
}

func dataSourceVPCDNSRecords() *schema.Resource {
	recordAttrs := []attrSpec{
		field(kindString, "id").computed().desc("Custom DNS record UUID."),
		field(kindString, "vpc_id").computed().desc("VPC UUID."),
		field(kindString, "project_id").computed().desc("Project UUID."),
		field(kindString, "hostname").computed().desc("DNS hostname."),
		field(kindListString, "ip_addresses").computed().desc("Resolved IP addresses."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Last update timestamp."),
	}
	autoAttrs := []attrSpec{
		field(kindString, "hostname").computed().desc("Auto-generated internal DNS hostname."),
		field(kindListString, "ip_addresses").computed().desc("Auto-registered IP addresses."),
		field(kindString, "source_type").computed().desc("Source resource type (`vm` or `load_balancer`)."),
		field(kindString, "source_id").computed().desc("Source resource UUID."),
		field(kindString, "source_name").computed().desc("Source resource name."),
		field(kindBool, "overridden").computed().desc("Whether a custom VPC DNS record overrides this auto-generated hostname."),
	}
	recordsSchema := &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Custom DNS records configured on the VPC.",
		Elem:        &schema.Resource{Schema: buildSchema(computedAttrs(recordAttrs))},
	}
	autoSchema := &schema.Schema{
		Type:        schema.TypeList,
		Computed:    true,
		Description: "Auto-registered internal DNS records generated from active instances and load balancers in the VPC.",
		Elem:        &schema.Resource{Schema: buildSchema(computedAttrs(autoAttrs))},
	}

	s := buildSchema([]attrSpec{
		field(kindString, "project_id").required().validateWith(validateUUIDString).desc("Project owning the VPC."),
		field(kindString, "vpc_id").required().validateWith(validateUUIDString).desc("VPC UUID to inspect."),
		field(kindString, "hostname").optional().desc("Optional hostname filter (case-insensitive exact match)."),
	})
	s["records"] = recordsSchema
	s["auto_records"] = autoSchema

	return &schema.Resource{
		Description: "Lists custom and auto-registered native OVN internal DNS records for a LatticeVE VPC.",
		Schema:      s,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			projectID := toString(d.Get("project_id"))
			vpcID := toString(d.Get("vpc_id"))
			filterHost := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(toString(d.Get("hostname"))), "."))

			data, err := client.Get(ctx, resolvePath("/api/v1/projects/{project_id}/vpcs/{vpc_id}/dns-records", d), nil)
			if err != nil {
				return diag.FromErr(err)
			}

			rawRecords, err := listItems(data, "records")
			if err != nil {
				return diag.FromErr(err)
			}
			filteredRecords := make([]map[string]any, 0, len(rawRecords))
			for _, item := range rawRecords {
				if filterHost != "" && strings.ToLower(toString(item["hostname"])) != filterHost {
					continue
				}
				filteredRecords = append(filteredRecords, item)
			}
			coercedRecords, err := coerceValue(filteredRecords, recordsSchema)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("records", coercedRecords); err != nil {
				return diag.FromErr(err)
			}

			rawAuto, err := listItems(data, "auto_records")
			if err != nil {
				return diag.FromErr(err)
			}
			filteredAuto := make([]map[string]any, 0, len(rawAuto))
			for _, item := range rawAuto {
				if filterHost != "" && strings.ToLower(toString(item["hostname"])) != filterHost {
					continue
				}
				filteredAuto = append(filteredAuto, item)
			}
			coercedAuto, err := coerceValue(filteredAuto, autoSchema)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("auto_records", coercedAuto); err != nil {
				return diag.FromErr(err)
			}

			d.SetId(projectID + "/" + vpcID)
			return nil
		},
	}
}
