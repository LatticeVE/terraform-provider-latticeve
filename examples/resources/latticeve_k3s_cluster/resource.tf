# Libvirt-based k3s cluster with autoscaling, auto-upgrade, and SSH access
resource "latticeve_k3s_cluster" "demo" {
  project_id                = latticeve_project.example.id
  name                      = "demo"
  network_id                = latticeve_network.app.id
  storage_pool_id           = latticeve_storage_pool.nfs.id
  runtime                   = "libvirt"
  cni                       = "cilium"
  k3s_version               = "v1.32.3+k3s1"
  template_id               = latticeve_template.ubuntu.id
  control_plane_offering_id = latticeve_instance_type.small.id
  worker_offering_id        = latticeve_instance_type.small.id
  control_plane_count       = 1
  worker_count              = 2
  ssh_key_ids               = [latticeve_ssh_key.deploy.id]

  autoscale_enabled      = true
  min_workers            = 1
  max_workers            = 4
  scale_up_cpu_percent   = 80
  scale_down_cpu_percent = 25
  cooldown_seconds       = 300

  auto_upgrade_enabled = true
  upgrade_channel      = "patch"
}

# Firecracker microVM k3s cluster using the official K3s image catalog
# (template_id is omitted and auto-resolved from k3s_version)
resource "latticeve_k3s_cluster" "firecracker" {
  project_id                = latticeve_project.example.id
  name                      = "fc-k3s"
  network_id                = latticeve_network.app.id
  storage_pool_id           = latticeve_storage_pool.nfs.id
  runtime                   = "firecracker"
  cni                       = "cilium"
  k3s_version               = "v1.32.3+k3s1"
  control_plane_offering_id = latticeve_instance_type.small.id
  worker_offering_id        = latticeve_instance_type.small.id
  control_plane_count       = 1
  worker_count              = 2
}
