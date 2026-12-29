resource "latticeve_load_balancer" "web" {
  project_id = latticeve_project.example.id
  vpc_id     = latticeve_vpc.main.id
  name       = "web-lb"
  vip        = "10.20.1.10"
  protocol   = "tcp"
  vip_port   = 443

  backends {
    ip   = "10.20.1.21"
    port = 8443
  }

  backends {
    ip   = "10.20.1.22"
    port = 8443
  }
}
