resource "latticeve_vpc_peering" "main_to_shared" {
  project_id = latticeve_project.example.id
  zone_id    = latticeve_zone.example.id
  name       = "main-to-shared"
  vpc_a_id   = latticeve_vpc.main.id
  vpc_b_id   = latticeve_vpc.shared.id
}
