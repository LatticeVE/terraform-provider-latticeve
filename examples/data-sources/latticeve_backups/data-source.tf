data "latticeve_backups" "example" {
  project_id = latticeve_project.example.id
  state      = "ready"
}
