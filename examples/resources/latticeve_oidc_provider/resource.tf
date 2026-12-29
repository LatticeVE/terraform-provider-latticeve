resource "latticeve_oidc_provider" "keycloak" {
  name          = "keycloak"
  display_name  = "Corporate SSO"
  preset        = "keycloak"
  issuer        = "https://sso.example.com/realms/latticeve"
  client_id     = "latticeve-controller"
  client_secret = var.oidc_client_secret
  redirect_url  = "https://latticeve.example.com:8443/auth/callback"
  scopes        = ["openid", "profile", "email"]
  enabled       = true
}
