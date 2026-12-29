resource "latticeve_instance_group" "web_tier" {
  project_id  = latticeve_project.example.id
  name        = "web-tier"
  description = "Frontend web servers"
  vm_ids      = [latticeve_vm.web.id]
}
