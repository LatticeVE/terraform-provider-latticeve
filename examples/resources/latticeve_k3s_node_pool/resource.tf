resource "latticeve_k3s_node_pool" "compute" {
  project_id        = latticeve_project.example.id
  cluster_id        = latticeve_k3s_cluster.demo.id
  name              = "compute"
  offering_id       = latticeve_instance_type.small.id
  architecture      = "amd64"
  desired_count     = 2
  autoscale_enabled = true
  min_nodes         = 1
  max_nodes         = 5

  labels = {
    "workload" = "batch"
  }

  taints {
    key    = "dedicated"
    value  = "batch"
    effect = "NoSchedule"
  }
}
