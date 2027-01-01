resource "latticeve_vm_nic" "secondary" {
  project_id = latticeve_project.example.id
  vm_id      = latticeve_vm.web.id
  network_id = latticeve_network.secondary.id
}
