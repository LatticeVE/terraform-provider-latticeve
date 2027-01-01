data "latticeve_vpc_dns_records" "example" {
  project_id = latticeve_project.example.id
  vpc_id     = latticeve_vpc.main.id
}
