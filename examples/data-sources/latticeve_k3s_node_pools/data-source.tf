data "latticeve_k3s_node_pools" "example" {
  project_id = latticeve_project.example.id
  cluster_id = latticeve_k3s_cluster.demo.id
}
