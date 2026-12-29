resource "latticeve_floating_ip" "web" {
  project_id          = latticeve_project.example.id
  zone_id             = latticeve_zone.example.id
  provider_network_id = latticeve_provider_network.example.id
  port_id             = var.vm_port_id
}
