resource "latticeve_autoscale_group" "workers" {
  project_id             = latticeve_project.example.id
  name                   = "worker-pool"
  template_id            = latticeve_template.ubuntu.id
  offering_id            = latticeve_instance_type.small.id
  network_id             = latticeve_network.app.id
  storage_pool_id        = latticeve_storage_pool.nfs.id
  min_members            = 1
  max_members            = 5
  desired_members        = 2
  scale_up_cpu_percent   = 75
  scale_down_cpu_percent = 25
  cooldown_seconds       = 180
  state                  = "enabled"
}
