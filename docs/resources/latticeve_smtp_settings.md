---
page_title: "latticeve_smtp_settings Resource"
description: "Manages cluster-wide LatticeVE SMTP and notification settings."
---

# latticeve_smtp_settings

Manages the cluster-wide SMTP and notification singleton through `GET` and `PUT /api/v1/cluster/smtp`. The API key used by the provider must belong to a system administrator.

## Example Usage

```hcl
resource "latticeve_smtp_settings" "main" {
  enabled           = true
  host              = "smtp.example.com"
  port              = 587
  tls_mode          = "starttls"
  username          = "latticeve"
  password          = var.smtp_password
  from_address      = "noreply@example.com"
  from_name         = "LatticeVE"
  notify_invites    = true
  notify_alerts     = true
  alert_recipients  = ["ops@example.com"]
  min_alert_severity = "warning"
}
```

## Argument Reference

- `enabled` (Required) Enable SMTP delivery for invitations and alerts.
- `host` (Required) SMTP server hostname. Must be non-empty when `enabled` is `true`.
- `port` (Optional) SMTP server port (1-65535). Defaults to `587`.
- `tls_mode` (Optional) SMTP transport security mode: `starttls`, `tls`, or `none`. Defaults to `starttls`.
- `username` (Required) SMTP username. May be empty for unauthenticated SMTP.
- `password` (Optional, Sensitive, Write-only) SMTP password. Write-only attributes require Terraform or OpenTofu 1.11+ and are not stored in plan or state. Omit to preserve the stored password.
- `clear_password` (Optional) Set to `true` to clear the stored SMTP password. Takes precedence over `password`.
- `from_address` (Required) Sender email address. Must be a valid address when `enabled` is `true`.
- `from_name` (Optional) Sender display name. Defaults to `LatticeVE`.
- `notify_invites` (Required) Send invitation emails.
- `notify_alerts` (Required) Send alert emails.
- `alert_recipients` (Required) List of alert recipient email addresses. Use `[]` for none.
- `min_alert_severity` (Optional) Minimum alert severity: `info`, `warning`, or `critical`. Defaults to `warning`.

## Attributes Reference

- `id` — Synthetic singleton ID, always `smtp`.
- `has_password` — Whether an SMTP password is stored.
- `updated_at` — Last update timestamp.

## Password Handling

The API never returns the SMTP password. `password` is a write-only attribute: Terraform does not store it in plan or state and only sends it when the attribute is present in configuration:

- configured `password` → set or replace the stored password;
- omitted `password` → preserve the existing password;
- `clear_password = true` → clear the stored password.

Write-only attributes require Terraform or OpenTofu 1.11+. Use `has_password` to observe whether the controller currently has a password stored.

## Import

Import the singleton with the synthetic ID:

```sh
terraform import latticeve_smtp_settings.main smtp
```

## Destroy Behavior

The LatticeVE API does not expose a DELETE endpoint for SMTP settings. `terraform destroy` removes the resource from Terraform state and emits a warning; the controller's SMTP settings remain unchanged. To stop email delivery before destroying, set `enabled = false` and apply.
