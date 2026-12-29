data "latticeve_ports" "vm_ports" {
  project_id = latticeve_project.example.id
  network_id = latticeve_network.app.id
  owner_type = "vm"
  owner_id   = latticeve_vm.web.id
}
