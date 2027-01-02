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

variable "worker_offering_id" {
  type = string
}

variable "template_id" {
  type        = string
  description = "Ready K3s-compatible template UUID matching runtime format."
}

variable "storage_pool_id" {
  type = string
}

variable "k3s_version" {
  type    = string
  default = "v1.37.4+k3s1"
}

variable "runtime" {
  type    = string
  default = "firecracker"
}

variable "name_prefix" {
  type    = string
  default = "tf-k3s"
}

variable "network_id" {
  type        = string
  default     = ""
  description = "Optional existing project network UUID reachable from the controller (when empty, creates an isolated VPC and routed subnet)."
}

variable "external_provider_network_id" {
  type        = string
  default     = ""
  description = "Optional external provider network UUID for VPC SNAT when creating a new VPC."
}

variable "cluster_autoscale_enabled" {
  type        = bool
  default     = true
  description = "Enable cluster-level worker autoscaling."
}

variable "pool_autoscale_enabled" {
  type        = bool
  default     = true
  description = "Enable compute node-pool autoscaling."
}

resource "latticeve_vpc" "k3s" {
  count                        = var.network_id == "" ? 1 : 0
  project_id                   = var.project_id
  zone_id                      = var.zone_id
  name                         = "${var.name_prefix}-vpc"
  cidr                         = "10.227.0.0/16"
  external_provider_network_id = var.external_provider_network_id != "" ? var.external_provider_network_id : null
}

resource "latticeve_network" "k3s" {
  count        = var.network_id == "" ? 1 : 0
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.k3s[0].id
  topology     = "routed"
  name         = "${var.name_prefix}-net"
  ipv4_cidr    = "10.227.1.0/24"
  ipv4_gateway = "10.227.1.1"
}

resource "latticeve_k3s_cluster" "main" {
  project_id                = var.project_id
  name                      = "${var.name_prefix}-cluster"
  network_id                = var.network_id != "" ? var.network_id : latticeve_network.k3s[0].id
  k3s_version               = var.k3s_version
  template_id               = var.template_id
  control_plane_offering_id = var.offering_id
  worker_offering_id        = var.worker_offering_id
  storage_pool_id           = var.storage_pool_id
  runtime                   = var.runtime
  cni                       = "cilium"
  control_plane_count       = 1
  worker_count              = 1

  autoscale_enabled      = var.cluster_autoscale_enabled
  min_workers            = 1
  max_workers            = 3
  scale_up_cpu_percent   = 80
  scale_down_cpu_percent = 25
  cooldown_seconds       = 300

  auto_upgrade_enabled = true
  upgrade_channel      = "patch"
  auto_heal_enabled    = true
}

resource "latticeve_k3s_node_pool" "compute" {
  project_id        = var.project_id
  cluster_id        = latticeve_k3s_cluster.main.id
  name              = "compute"
  offering_id       = var.worker_offering_id
  storage_pool_id   = var.storage_pool_id
  architecture      = "amd64"
  desired_count     = 1
  autoscale_enabled = var.pool_autoscale_enabled
  min_nodes         = 0
  max_nodes         = 4

  labels = {
    "workload" = "batch"
  }

  taints {
    key    = "dedicated"
    value  = "batch"
    effect = "NoSchedule"
  }
}

data "latticeve_k3s_clusters" "all" {
  project_id = var.project_id
  depends_on = [latticeve_k3s_cluster.main]
}

data "latticeve_k3s_node_pools" "main" {
  project_id = var.project_id
  cluster_id = latticeve_k3s_cluster.main.id
  depends_on = [latticeve_k3s_node_pool.compute]
}

output "cluster_id" {
  value = latticeve_k3s_cluster.main.id
}

output "api_endpoint" {
  value = latticeve_k3s_cluster.main.api_endpoint
}

output "node_pool_id" {
  value = latticeve_k3s_node_pool.compute.id
}
