resource "latticeve_backup_policy" "daily_vm" {
  project_id       = latticeve_project.example.id
  name             = "daily-vm-backup"
  source_type      = "vm"
  source_id        = latticeve_vm.web.id
  backup_target_id = latticeve_backup_target.s3.id
  interval_minutes = 1440
  retention_count  = 7
  retention_days   = 30
  quiesce          = true
  enabled          = true
}
