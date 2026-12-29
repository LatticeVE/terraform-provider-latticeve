resource "latticeve_account_member" "admin" {
  account_id     = latticeve_account.example.id
  issuer         = "https://sso.example.com/realms/latticeve"
  subject        = "bob@example.com"
  principal_type = "user"
  role           = "account_admin"
}
