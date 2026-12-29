# Global VM offerings
data "latticeve_vm_offerings" "global" {}

# Project-private VM offerings
data "latticeve_vm_offerings" "project" {
  project_id = var.project_id
}
