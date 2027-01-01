terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {}

variable "project_id" {
  type = string
}

variable "zone_id" {
  type = string
}

variable "offering_id" {
  type = string
}

variable "template_id" {
  type = string
}

variable "storage_pool_id" {
  type = string
}

variable "name_prefix" {
  type    = string
  default = "tf-smoke"
}

variable "vpc_name" {
  type    = string
  default = "tf-smoke-vpc"
}

variable "vpc_cidr" {
  type    = string
  default = "10.222.0.0/16"
}

variable "subnet_cidr" {
  type    = string
  default = "10.222.1.0/24"
}

variable "subnet_gateway" {
  type    = string
  default = "10.222.1.1"
}

variable "volume_size_bytes" {
  type    = number
  default = 1073741824
}

variable "policy_interval_minutes" {
  type    = number
  default = 60
}

variable "policy_retention_count" {
  type    = number
  default = 2
}

variable "webhook_min_severity" {
  type    = string
  default = "warning"
}

variable "webhook_clear_secret" {
  type    = bool
  default = false
}

resource "latticeve_vpc" "smoke" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = var.vpc_name
  cidr       = var.vpc_cidr
}

resource "latticeve_network" "smoke" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.smoke.id
  topology     = "routed"
  name         = "${var.name_prefix}-net"
  ipv4_cidr    = var.subnet_cidr
  ipv4_gateway = var.subnet_gateway
}

resource "latticeve_vpc_dns_record" "smoke" {
  project_id   = var.project_id
  vpc_id       = latticeve_vpc.smoke.id
  hostname     = "app.${var.name_prefix}.internal"
  ip_addresses = [cidrhost(var.subnet_cidr, 50)]
}

resource "latticeve_ssh_key" "smoke" {
  project_id = var.project_id
  name       = "${var.name_prefix}-key"
}

resource "latticeve_vm" "smoke" {
  project_id      = var.project_id
  name            = "${var.name_prefix}-vm"
  template_id     = var.template_id
  offering_id     = var.offering_id
  network_id      = latticeve_network.smoke.id
  storage_pool_id = var.storage_pool_id
  ssh_key_ids     = [latticeve_ssh_key.smoke.id]
}

resource "latticeve_volume" "smoke" {
  project_id      = var.project_id
  zone_id         = var.zone_id
  name            = "${var.name_prefix}-vol"
  storage_pool_id = var.storage_pool_id
  size_bytes      = var.volume_size_bytes
  format          = "raw"
  vm_id           = latticeve_vm.smoke.id
}

resource "latticeve_snapshot_policy" "smoke" {
  project_id       = var.project_id
  name             = "${var.name_prefix}-snap-policy"
  target_type      = "volume"
  target_id        = latticeve_volume.smoke.id
  interval_minutes = var.policy_interval_minutes
  retention_count  = var.policy_retention_count
  enabled          = false
}

resource "latticeve_alert_webhook" "smoke" {
  name           = "${var.name_prefix}-webhook"
  url            = "https://example.invalid/${var.name_prefix}"
  min_severity   = var.webhook_min_severity
  secret         = "smoke-initial-secret"
  secret_version = "1"
  clear_secret   = var.webhook_clear_secret
  enabled        = false
}

data "latticeve_vpc_dns_records" "smoke" {
  project_id = var.project_id
  vpc_id     = latticeve_vpc.smoke.id
  depends_on = [
    latticeve_vpc_dns_record.smoke,
    latticeve_vm.smoke,
  ]
}

data "latticeve_secondary_storage" "smoke" {}

output "vpc_id" {
  value = latticeve_vpc.smoke.id
}

output "vpc_name" {
  value = latticeve_vpc.smoke.name
}

output "vm_id" {
  value = latticeve_vm.smoke.id
}

output "vm_state" {
  value = latticeve_vm.smoke.state
}

output "volume_id" {
  value = latticeve_volume.smoke.id
}

output "volume_size_bytes" {
  value = latticeve_volume.smoke.size_bytes
}

output "volume_attached_vm_id" {
  value = latticeve_volume.smoke.attached_vm_id
}

output "webhook_has_secret" {
  value = latticeve_alert_webhook.smoke.has_secret
}

output "custom_dns_count" {
  value = length(data.latticeve_vpc_dns_records.smoke.records)
}

output "auto_dns_count" {
  value = length(data.latticeve_vpc_dns_records.smoke.auto_records)
}

output "secondary_storage_path" {
  value = data.latticeve_secondary_storage.smoke.path
}
