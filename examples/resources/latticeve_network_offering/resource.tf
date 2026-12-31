# Deprecated: use latticeve_network_profile instead.
resource "latticeve_network_offering" "routed" {
  name          = "isolated-routed-v4"
  topology      = "routed"
  ipv4_enabled  = true
  ipv6_enabled  = false
  dhcp4_enabled = true
  dhcp6_enabled = false
  ra_enabled    = false
}
