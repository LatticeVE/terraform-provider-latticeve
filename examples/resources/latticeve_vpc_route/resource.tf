resource "latticeve_vpc_route" "corp" {
  project_id       = latticeve_project.example.id
  vpc_id           = latticeve_vpc.main.id
  destination_cidr = "172.16.0.0/16"
  next_hop         = "10.20.1.254"
}
