resource "latticeve_port_forwarding" "ssh" {
  project_id     = latticeve_project.example.id
  floating_ip_id = latticeve_floating_ip.web.id
  name           = "bastion-ssh"
  protocol       = "tcp"
  public_port    = 2222
  target_ip      = "10.20.1.15"
  private_port   = 22
}
