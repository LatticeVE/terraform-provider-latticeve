# Global network profiles
data "latticeve_network_profiles" "global" {}

# Project-private network profiles
data "latticeve_network_profiles" "project" {
  project_id = var.project_id
}
