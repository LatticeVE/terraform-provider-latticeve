resource "latticeve_provider_network" "example" {
  zone_id               = latticeve_zone.example.id
  name                  = "external-wan"
  physical_network      = "physnet1"
  vlan_id               = 0
  mtu                   = 1500
  ipv4_cidr             = "192.0.2.0/24"
  ipv4_gateway          = "192.0.2.1"
  ipv4_allocation_start = "192.0.2.100"
  ipv4_allocation_end   = "192.0.2.200"
  state                 = "enabled"
}
