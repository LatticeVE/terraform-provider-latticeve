resource "latticeve_vm" "web" {
  project_id      = latticeve_project.example.id
  name            = "web-01"
  template_id     = latticeve_template.ubuntu.id
  offering_id     = latticeve_instance_type.small.id
  network_id      = latticeve_network.app.id
  storage_pool_id = latticeve_storage_pool.nfs.id
  ssh_key_ids     = [latticeve_ssh_key.deploy.id]

  cloud_init_user_data = <<-EOF
    #cloud-config
    package_update: true
    packages:
      - nginx
  EOF
}
