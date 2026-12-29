# Global network offerings
data "latticeve_network_offerings" "global" {}

# Project-private network offerings
data "latticeve_network_offerings" "project" {
  project_id = var.project_id
}
