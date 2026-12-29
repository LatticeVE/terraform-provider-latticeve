resource "latticeve_snapshot_policy" "nightly_vm" {
  project_id       = latticeve_project.example.id
  name             = "nightly-vm"
  target_type      = "vm"
  target_id        = latticeve_vm.web.id
  interval_minutes = 1440
  retention_count  = 7
  retention_days   = 30
  quiesce          = true
  enabled          = true
}
