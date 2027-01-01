package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceAlertWebhook() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().validateWith(validateText(128, true)).desc("Alert webhook name."),
		field(kindString, "url").required().validateWith(validateHTTPSURL).desc("Destination HTTPS webhook URL."),
		field(kindString, "secret").optional().sensitive().writeOnly().desc("Optional HMAC-SHA256 signing secret. Write-only; not stored in Terraform state. Omit on update to preserve the existing secret."),
		field(kindString, "secret_version").optional().notSent().desc("Arbitrary version tag; change to rotate the write-only secret."),
		field(kindBool, "clear_secret").optional().defaultVal(false).notSent().desc("Set to true to clear the stored HMAC signing secret. Takes precedence over secret."),
		field(kindString, "min_severity").optional().defaultVal("warning").validateWith(validation.StringInSlice([]string{"info", "warning", "critical"}, false)).desc("Minimum alert severity: info, warning, or critical. Defaults to warning."),
		field(kindSetString, "categories").optional().desc("Optional alert categories to filter on (empty delivers all categories)."),
		field(kindBool, "enabled").optional().computed().desc("Whether webhook delivery is enabled."),
		field(kindBool, "has_secret").computed().desc("Whether an HMAC signing secret is stored."),
		field(kindInt, "last_status_code").computed().desc("HTTP status code from the most recent delivery attempt."),
		field(kindString, "last_error").computed().desc("Error message from the most recent failed delivery attempt."),
		field(kindString, "last_delivered_at").computed().desc("Timestamp of the most recent delivery attempt."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description:   "Manages a cluster-wide LatticeVE alert webhook destination with optional HMAC-SHA256 signing.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/cluster/alert-webhooks"),
		createWrapper: "webhook",
		readPath:      pathTemplate("/api/v1/cluster/alert-webhooks"),
		readWrapper:   "webhooks",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			payload := map[string]any{}
			if d.HasChange("name") {
				payload["name"] = toString(d.Get("name"))
			}
			if d.HasChange("url") {
				payload["url"] = toString(d.Get("url"))
			}
			if d.HasChange("min_severity") {
				payload["min_severity"] = toString(d.Get("min_severity"))
			}
			if d.HasChange("categories") {
				payload["categories"] = stringSlice(d.Get("categories"))
			}
			if d.HasChange("enabled") {
				payload["enabled"] = d.Get("enabled").(bool)
			}
			if clear, _ := d.Get("clear_secret").(bool); clear {
				payload["secret"] = ""
			} else if secret, ok := writeOnlyString(d, "secret"); ok {
				payload["secret"] = secret
			}
			if len(payload) == 0 {
				return nil
			}
			_, err := client.Patch(ctx, resolvePath("/api/v1/cluster/alert-webhooks/{id}", d), payload)
			return err
		},
		deletePath: pathTemplate("/api/v1/cluster/alert-webhooks/{id}"),
	})
	res.CustomizeDiff = func(_ context.Context, d *schema.ResourceDiff, _ any) error {
		if d.HasChange("clear_secret") || d.HasChange("secret_version") {
			if err := d.SetNewComputed("has_secret"); err != nil {
				return err
			}
		}
		return nil
	}
	return res
}
