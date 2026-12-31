# Routed subnet inside a VPC (vpc_id is required for routed offerings;
# configure outbound SNAT via external_provider_network_id on latticeve_vpc).
resource "latticeve_network" "app" {
  project_id   = latticeve_project.example.id
  zone_id      = latticeve_zone.example.id
  offering_id  = latticeve_network_offering.routed.id
  vpc_id       = latticeve_vpc.main.id
  name         = "app-subnet"
  ipv4_cidr    = "10.20.1.0/24"
  ipv4_gateway = "10.20.1.1"
  ipv6_prefix  = "fd00:20:1::/64"
  ipv6_gateway = "fd00:20:1::1"
}

# Standalone provider-backed L2 bridge network (no VPC).
resource "latticeve_network" "lan" {
  project_id          = latticeve_project.example.id
  zone_id             = latticeve_zone.example.id
  offering_id         = latticeve_network_offering.l2.id
  provider_network_id = latticeve_provider_network.example.id
  name                = "lan-l2"
  ipv4_cidr           = "192.168.1.0/24"
  ipv4_gateway        = "192.168.1.1"
}
