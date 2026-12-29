resource "latticeve_affinity_group" "ha_spread" {
  project_id  = latticeve_project.example.id
  name        = "ha-spread"
  type        = "host_anti_affinity"
  description = "Spread replicas across separate compute hosts"
  vm_ids      = [latticeve_vm.web.id]
}
