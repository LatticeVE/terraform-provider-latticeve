resource "latticeve_network" "app" {
  project_id                   = latticeve_project.example.id
  zone_id                      = latticeve_zone.example.id
  offering_id                  = latticeve_network_offering.routed.id
  vpc_id                       = latticeve_vpc.main.id
  name                         = "app-subnet"
  ipv4_cidr                    = "10.20.1.0/24"
  ipv4_gateway                 = "10.20.1.1"
  ipv6_prefix                  = "fd00:20:1::/64"
  ipv6_gateway                 = "fd00:20:1::1"
  external_provider_network_id = latticeve_provider_network.example.id
}
