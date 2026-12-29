resource "latticeve_alert_webhook" "ops" {
  name         = "ops-pagerduty"
  url          = "https://hooks.example.com/latticeve"
  secret       = var.webhook_hmac_secret
  min_severity = "warning"
  categories   = ["host", "quota", "k3s"]
  enabled      = true
}
