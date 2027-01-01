package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const smtpSettingsResourceID = "smtp"

func resourceSMTPSettings() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindBool, "enabled").required().desc("Enable SMTP delivery for invitations and alerts."),
		field(kindString, "host").required().desc("SMTP server hostname."),
		field(kindInt, "port").optional().defaultVal(587).validateWith(validation.IntBetween(1, 65535)).desc("SMTP server port (1-65535). Defaults to 587."),
		field(kindString, "tls_mode").optional().defaultVal("starttls").validateWith(validation.StringInSlice([]string{"starttls", "tls", "none"}, false)).desc("SMTP transport security mode: starttls, tls, or none. Defaults to starttls."),
		field(kindString, "username").required().desc("SMTP username. May be empty for unauthenticated SMTP."),
		field(kindString, "password").optional().sensitive().writeOnly().desc("SMTP password. Write-only; not stored in Terraform state. Omit to preserve the existing password."),
		field(kindString, "password_version").optional().notSent().desc("Arbitrary version tag; change to rotate the write-only password."),
		field(kindBool, "clear_password").optional().defaultVal(false).notSent().desc("Set to true to clear the stored SMTP password. Takes precedence over password."),
		field(kindString, "from_address").required().desc("Sender email address. Must be a valid address when enabled."),
		field(kindString, "from_name").optional().defaultVal("LatticeVE").desc("Sender display name. Defaults to LatticeVE."),
		field(kindBool, "notify_invites").required().desc("Send invitation emails."),
		field(kindBool, "notify_alerts").required().desc("Send alert emails."),
		field(kindSetString, "alert_recipients").required().desc("Alert recipient email addresses."),
		field(kindString, "min_alert_severity").optional().defaultVal("warning").validateWith(validation.StringInSlice([]string{"info", "warning", "critical"}, false)).desc("Minimum alert severity: info, warning, or critical. Defaults to warning."),
		field(kindBool, "has_password").computed().desc("Whether an SMTP password is stored."),
		field(kindString, "updated_at").computed().desc("Last update timestamp."),
	}

	return newResource(resourceConfig{
		description: "Manages cluster-wide SMTP and notification settings. The LatticeVE API has no DELETE endpoint for this singleton; Terraform destroy removes it from state and leaves the controller settings unchanged.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if err := putSMTPSettings(ctx, d, client); err != nil {
				return err
			}
			d.SetId(smtpSettingsResourceID)
			return nil
		},
		readPath:    pathTemplate("/api/v1/cluster/smtp"),
		readWrapper: "smtp",
		readSingle:  true,
		afterRead: func(_ context.Context, d *schema.ResourceData, _ *Client, _ map[string]any) error {
			d.SetId(smtpSettingsResourceID)
			return d.Set("id", smtpSettingsResourceID)
		},
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			return putSMTPSettings(ctx, d, client)
		},
		deleteNoop: true,
		importCustom: func(_ context.Context, d *schema.ResourceData, _ any) ([]*schema.ResourceData, error) {
			d.SetId(smtpSettingsResourceID)
			return []*schema.ResourceData{d}, nil
		},
	})
}

func putSMTPSettings(ctx context.Context, d *schema.ResourceData, client *Client) error {
	payload := map[string]any{
		"enabled":            d.Get("enabled").(bool),
		"host":               toString(d.Get("host")),
		"port":               d.Get("port").(int),
		"tls_mode":           toString(d.Get("tls_mode")),
		"username":           toString(d.Get("username")),
		"from_address":       toString(d.Get("from_address")),
		"from_name":          toString(d.Get("from_name")),
		"notify_invites":     d.Get("notify_invites").(bool),
		"notify_alerts":      d.Get("notify_alerts").(bool),
		"alert_recipients":   stringSlice(d.Get("alert_recipients")),
		"min_alert_severity": toString(d.Get("min_alert_severity")),
	}
	if clear, _ := d.Get("clear_password").(bool); clear {
		payload["password"] = ""
	} else if password, ok := writeOnlyString(d, "password"); ok {
		payload["password"] = password
	}
	_, err := client.Put(ctx, "/api/v1/cluster/smtp", payload)
	return err
}

func stringSlice(value any) []string {
	items := toSlice(value)
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, toString(item))
	}
	return out
}
