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

variable "network_id" {
  type = string
}

variable "template_id" {
  type = string
}

variable "offering_id" {
  type = string
}

resource "latticeve_k3s_cluster" "demo" {
  project_id                = var.project_id
  name                      = "demo"
  network_id                = var.network_id
  k3s_version               = "v1.32.3+k3s1"
  template_id               = var.template_id
  control_plane_offering_id = var.offering_id
  worker_offering_id        = var.offering_id
  control_plane_count       = 1
  worker_count              = 2

  autoscale_enabled      = true
  min_workers            = 1
  max_workers            = 4
  scale_up_cpu_percent   = 80
  scale_down_cpu_percent = 25
  cooldown_seconds       = 300

  auto_upgrade_enabled = true
  upgrade_channel      = "patch"

  # SSH access is for libvirt clusters only. Do not set these for Firecracker.
  # ssh_key_ids = ["..."]
}

output "k3s_api_endpoint" {
  value = latticeve_k3s_cluster.demo.api_endpoint
}

output "k3s_join_token" {
  value     = latticeve_k3s_cluster.demo.join_token
  sensitive = true
}

output "k3s_last_upgraded_at" {
  value = latticeve_k3s_cluster.demo.last_upgraded_at
}
