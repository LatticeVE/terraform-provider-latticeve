resource "latticeve_smtp_settings" "main" {
  enabled            = true
  host               = "smtp.example.com"
  port               = 587
  tls_mode           = "starttls"
  username           = "latticeve"
  password           = var.smtp_password
  from_address       = "noreply@example.com"
  from_name          = "LatticeVE"
  notify_invites     = true
  notify_alerts      = true
  alert_recipients   = ["ops@example.com"]
  min_alert_severity = "warning"
}
