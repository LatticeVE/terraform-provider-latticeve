data "latticeve_host_pci_devices" "example" {
  zone_id = latticeve_zone.example.id
  host_id = var.host_id
}
