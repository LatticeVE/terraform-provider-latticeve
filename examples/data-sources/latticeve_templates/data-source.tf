# Global templates
data "latticeve_templates" "global" {}

# Project-private templates
data "latticeve_templates" "project" {
  project_id = var.project_id
}
