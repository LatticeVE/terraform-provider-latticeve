resource "latticeve_security_group" "web" {
  project_id  = latticeve_project.example.id
  name        = "web-sg"
  description = "Allow HTTP/HTTPS and SSH ingress"
}
