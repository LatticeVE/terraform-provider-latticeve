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

variable "storage_pool_id" {
  type = string
}

variable "name_prefix" {
  type    = string
  default = "tf-backup-dr"
}

variable "s3_endpoint" {
  type    = string
  default = "https://s3.example.invalid"
}

variable "s3_bucket" {
  type    = string
  default = "latticeve-backups"
}

variable "s3_access_key_id" {
  type    = string
  default = "example-access-key"
}

variable "target_enabled" {
  type    = bool
  default = false
}

variable "enable_nfs_target" {
  type    = bool
  default = false
}

variable "nfs_server" {
  type    = string
  default = "10.0.0.10"
}

variable "nfs_export_path" {
  type    = string
  default = "/export/backups"
}

variable "nfs_local_path" {
  type    = string
  default = "/mnt/latticeve-backups"
}

resource "latticeve_volume" "protected" {
  project_id      = var.project_id
  zone_id         = var.zone_id
  storage_pool_id = var.storage_pool_id
  name            = "${var.name_prefix}-vol"
  size_bytes      = 1073741824 # 1 GiB
  format          = "raw"
}

resource "latticeve_backup_target" "s3" {
  name                         = "${var.name_prefix}-s3"
  description                  = "Off-cluster S3-compatible backup repository"
  kind                         = "s3"
  enabled                      = var.target_enabled
  s3_endpoint                  = var.s3_endpoint
  s3_bucket                    = var.s3_bucket
  s3_prefix                    = "dr"
  s3_region                    = "us-east-1"
  s3_force_path_style          = true
  s3_access_key_id             = var.s3_access_key_id
  s3_secret_access_key         = "replace-with-real-secret"
  s3_secret_access_key_version = "1"
}

resource "latticeve_backup_target" "nfs" {
  count           = var.enable_nfs_target ? 1 : 0
  name            = "${var.name_prefix}-nfs"
  description     = "Dedicated NFS backup export"
  kind            = "nfs"
  enabled         = false
  nfs_server      = var.nfs_server
  nfs_export_path = var.nfs_export_path
  nfs_local_path  = var.nfs_local_path
}

resource "latticeve_backup_policy" "volume" {
  project_id       = var.project_id
  name             = "${var.name_prefix}-policy"
  source_type      = "volume"
  source_id        = latticeve_volume.protected.id
  backup_target_id = latticeve_backup_target.s3.id
  interval_minutes = 1440
  retention_count  = 7
  retention_days   = 30
  enabled          = false
}

resource "latticeve_snapshot_policy" "local" {
  project_id       = var.project_id
  name             = "${var.name_prefix}-snap-policy"
  target_type      = "volume"
  target_id        = latticeve_volume.protected.id
  interval_minutes = 60
  retention_count  = 24
  enabled          = false
}

resource "latticeve_alert_webhook" "dr_alerts" {
  name           = "${var.name_prefix}-alerts"
  url            = "https://example.invalid/${var.name_prefix}-alerts"
  min_severity   = "warning"
  secret         = "replace-with-hmac-secret"
  secret_version = "1"
  enabled        = false
}

data "latticeve_backup_targets" "all" {
  depends_on = [latticeve_backup_target.s3]
}

data "latticeve_backup_policies" "all" {
  project_id = var.project_id
  depends_on = [latticeve_backup_policy.volume]
}

data "latticeve_backups" "all" {
  project_id = var.project_id
}

output "s3_target_id" {
  value = latticeve_backup_target.s3.id
}

output "backup_policy_id" {
  value = latticeve_backup_policy.volume.id
}
