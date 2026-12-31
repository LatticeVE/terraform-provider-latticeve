# Deprecated: configure topology, dhcp4_enabled, dhcp6_enabled, and ra_enabled directly on latticeve_network instead.
resource "latticeve_network_profile" "routed" {
  name          = "isolated-routed-v4"
  topology      = "routed"
  ipv4_enabled  = true
  ipv6_enabled  = false
  dhcp4_enabled = true
  dhcp6_enabled = false
  ra_enabled    = false
}
