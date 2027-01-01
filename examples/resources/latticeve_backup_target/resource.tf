resource "latticeve_backup_target" "s3" {
  name                         = "offsite-s3"
  description                  = "Primary S3-compatible backup repository"
  kind                         = "s3"
  enabled                      = true
  is_default                   = true
  s3_endpoint                  = "https://minio.example.com:9000"
  s3_bucket                    = "latticeve-backups"
  s3_prefix                    = "prod"
  s3_region                    = "us-east-1"
  s3_force_path_style          = true
  s3_access_key_id             = var.s3_access_key_id
  s3_secret_access_key         = var.s3_secret_access_key
  s3_secret_access_key_version = "1"
}
