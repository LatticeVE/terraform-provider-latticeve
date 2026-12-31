# Routed dual-stack subnet inside a VPC (topology defaults to "routed" when vpc_id is set;
# configure outbound SNAT via external_provider_network_id on latticeve_vpc).
resource "latticeve_network" "app" {
  project_id    = latticeve_project.example.id
  zone_id       = latticeve_zone.example.id
  vpc_id        = latticeve_vpc.main.id
  name          = "app-subnet"
  topology      = "routed"
  dhcp4_enabled = true
  dhcp6_enabled = true
  ra_enabled    = true
  ipv4_cidr     = "10.20.1.0/24"
  ipv4_gateway  = "10.20.1.1"
  ipv6_prefix   = "fd00:20:1::/64"
  ipv6_gateway  = "fd00:20:1::1"
}

# Direct LAN/VLAN L2 bridge network (no VPC; dhcp4_enabled defaults to false so your
# external router/firewall DHCP serves IPs on the physical VLAN).
resource "latticeve_network" "lan" {
  project_id          = latticeve_project.example.id
  zone_id             = latticeve_zone.example.id
  provider_network_id = latticeve_provider_network.example.id
  name                = "lan-l2"
  topology            = "l2"
  ipv4_cidr           = "192.168.1.0/24"
  ipv4_gateway        = "192.168.1.1"
}
