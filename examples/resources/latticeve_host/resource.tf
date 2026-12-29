resource "latticeve_host" "example" {
  zone_id            = latticeve_zone.example.id
  name               = "compute-01"
  management_address = "10.88.0.11"
}
