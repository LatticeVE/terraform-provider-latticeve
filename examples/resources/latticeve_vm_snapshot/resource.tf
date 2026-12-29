resource "latticeve_vm_snapshot" "before_upgrade" {
  project_id  = latticeve_project.example.id
  vm_id       = latticeve_vm.web.id
  name        = "before-upgrade"
  description = "Pre-upgrade checkpoint"
  quiesce     = true
}
