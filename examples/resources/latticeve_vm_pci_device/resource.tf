resource "latticeve_vm_pci_device" "gpu" {
  project_id    = latticeve_project.example.id
  vm_id         = latticeve_vm.gpu_worker.id
  pci_device_id = latticeve_host_pci_device.gpu.device_id
}
