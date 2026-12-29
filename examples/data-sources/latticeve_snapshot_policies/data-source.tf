data "latticeve_snapshot_policies" "vm" {
  project_id  = latticeve_project.example.id
  target_type = "vm"
}
