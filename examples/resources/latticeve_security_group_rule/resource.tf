resource "latticeve_security_group_rule" "https_ingress" {
  project_id        = latticeve_project.example.id
  security_group_id = latticeve_security_group.web.id
  direction         = "ingress"
  priority          = 100
  action            = "allow"
  protocol          = "tcp"
  remote_cidr       = "0.0.0.0/0"
  port_start        = 443
  port_end          = 443
}
