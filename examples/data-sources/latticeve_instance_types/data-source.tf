# Global instance types
data "latticeve_instance_types" "global" {}

# Project-private instance types
data "latticeve_instance_types" "project" {
  project_id = var.project_id
}
