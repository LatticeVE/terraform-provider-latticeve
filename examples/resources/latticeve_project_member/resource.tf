resource "latticeve_project_member" "operator" {
  project_id     = latticeve_project.example.id
  issuer         = "https://sso.example.com/realms/latticeve"
  subject        = "alice@example.com"
  principal_type = "user"
  role           = "project_operator"
}
