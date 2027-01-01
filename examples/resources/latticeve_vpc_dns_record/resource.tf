resource "latticeve_vpc_dns_record" "app" {
  project_id   = latticeve_project.example.id
  vpc_id       = latticeve_vpc.main.id
  hostname     = "app.internal.local"
  ip_addresses = ["10.20.1.50"]
}
