resource "latticeve_vpc" "main" {
  project_id                   = latticeve_project.example.id
  zone_id                      = latticeve_zone.example.id
  name                         = "main-vpc"
  cidr                         = "10.20.0.0/16"
  external_provider_network_id = latticeve_provider_network.example.id
}
