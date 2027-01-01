data "latticeve_pci_devices" "available" {
  project_id     = latticeve_project.example.id
  available_only = true
}
