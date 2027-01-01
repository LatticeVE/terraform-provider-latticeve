resource "latticeve_host_pci_device" "gpu" {
  zone_id             = latticeve_zone.example.id
  host_id             = var.host_id
  device_id           = var.pci_device_id
  passthrough_enabled = true
}
