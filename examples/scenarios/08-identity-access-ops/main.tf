terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {}

variable "name_prefix" {
  type    = string
  default = "tf-iam"
}

variable "member_issuer" {
  type    = string
  default = "https://sso.example.invalid/realms/latticeve"
}

variable "member_subject" {
  type    = string
  default = "alice@example.invalid"
}

variable "enable_cluster_auth_ops" {
  type        = bool
  default     = false
  description = "Manage cluster-wide OIDC provider and SMTP settings."
}

resource "latticeve_account" "team" {
  name = "${var.name_prefix}-account"
}

resource "latticeve_project" "app" {
  account_id = latticeve_account.team.id
  name       = "${var.name_prefix}-project"

  quotas = {
    instances     = 10
    vcpus         = 32
    memory_bytes  = 68719476736
    storage_bytes = 1099511627776
  }
}

resource "latticeve_account_member" "alice" {
  account_id     = latticeve_account.team.id
  issuer         = var.member_issuer
  subject        = var.member_subject
  principal_type = "user"
  role           = "account_reader"
}

resource "latticeve_project_member" "alice" {
  project_id     = latticeve_project.app.id
  issuer         = var.member_issuer
  subject        = var.member_subject
  principal_type = "user"
  role           = "project_operator"
}

resource "latticeve_api_key" "ci" {
  name            = "${var.name_prefix}-ci-key"
  expires_in_days = 30
}

resource "latticeve_oidc_provider" "sso" {
  count                 = var.enable_cluster_auth_ops ? 1 : 0
  name                  = "${var.name_prefix}-oidc"
  display_name          = "Example OIDC"
  preset                = "keycloak"
  issuer                = var.member_issuer
  client_id             = "latticeve-controller"
  client_secret         = "replace-with-oidc-secret"
  client_secret_version = "1"
  redirect_url          = "https://latticeve.example.invalid:8443/auth/callback"
  scopes                = ["openid", "profile", "email"]
  enabled               = false
}

resource "latticeve_smtp_settings" "mail" {
  count            = var.enable_cluster_auth_ops ? 1 : 0
  enabled          = false
  host             = "smtp.example.invalid"
  port             = 587
  tls_mode         = "starttls"
  username         = "latticeve"
  password         = "replace-with-smtp-password"
  password_version = "1"
  from_address     = "noreply@example.invalid"
  from_name        = "LatticeVE"
  notify_invites   = true
  notify_alerts    = true
  alert_recipients = ["ops@example.invalid"]
}

data "latticeve_accounts" "all" {
  depends_on = [latticeve_account.team]
}

data "latticeve_projects" "all" {
  depends_on = [latticeve_project.app]
}

data "latticeve_api_keys" "all" {
  depends_on = [latticeve_api_key.ci]
}

data "latticeve_oidc_providers" "all" {}

output "account_id" {
  value = latticeve_account.team.id
}

output "project_id" {
  value = latticeve_project.app.id
}

output "api_key_id" {
  value = latticeve_api_key.ci.id
}
