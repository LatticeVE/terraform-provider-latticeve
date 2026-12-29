# All VMs in a project
data "latticeve_vms" "all" {
  project_id = var.project_id
}

# Only VMs owned by a specific K3s cluster
data "latticeve_vms" "cluster_nodes" {
  project_id     = var.project_id
  k3s_cluster_id = var.k3s_cluster_id
}
