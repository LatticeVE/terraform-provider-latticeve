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
  default = "tf-ha"
}

variable "replica_count" {
  type    = number
  default = 2
}

variable "group_description" {
  type    = string
  default = "HA placement replicas"
}

variable "autoscale_max_members" {
  type    = number
  default = 4
}

resource "latticeve_vpc" "ha" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = "${var.name_prefix}-vpc"
  cidr       = "10.226.0.0/16"
}

resource "latticeve_network" "ha" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.ha.id
  topology     = "routed"
  name         = "${var.name_prefix}-net"
  ipv4_cidr    = "10.226.1.0/24"
  ipv4_gateway = "10.226.1.1"
}

resource "latticeve_vm" "replica" {
  count           = var.replica_count
  project_id      = var.project_id
  name            = "${var.name_prefix}-vm-${count.index + 1}"
  template_id     = var.template_id
  offering_id     = var.offering_id
  network_id      = latticeve_network.ha.id
  storage_pool_id = var.storage_pool_id
}

resource "latticeve_instance_group" "web" {
  project_id  = var.project_id
  name        = "${var.name_prefix}-group"
  description = var.group_description
  vm_ids      = latticeve_vm.replica[*].id
}

resource "latticeve_affinity_group" "spread" {
  project_id  = var.project_id
  name        = "${var.name_prefix}-spread"
  type        = "host_anti_affinity"
  description = "Keep replicas on separate compute hosts"
  vm_ids      = latticeve_vm.replica[*].id
}

resource "latticeve_autoscale_group" "workers" {
  project_id             = var.project_id
  name                   = "${var.name_prefix}-asg"
  template_id            = var.template_id
  offering_id            = var.offering_id
  network_id             = latticeve_network.ha.id
  storage_pool_id        = var.storage_pool_id
  min_members            = 1
  max_members            = var.autoscale_max_members
  desired_members        = 1
  scale_up_cpu_percent   = 80
  scale_down_cpu_percent = 25
  cooldown_seconds       = 300
  state                  = "disabled"
}

data "latticeve_instance_groups" "all" {
  project_id = var.project_id
  depends_on = [latticeve_instance_group.web]
}

data "latticeve_affinity_groups" "all" {
  project_id = var.project_id
  depends_on = [latticeve_affinity_group.spread]
}

data "latticeve_autoscale_groups" "all" {
  project_id = var.project_id
  depends_on = [latticeve_autoscale_group.workers]
}

output "instance_group_id" {
  value = latticeve_instance_group.web.id
}

output "affinity_group_id" {
  value = latticeve_affinity_group.spread.id
}

output "autoscale_group_id" {
  value = latticeve_autoscale_group.workers.id
}

output "replica_ids" {
  value = latticeve_vm.replica[*].id
}
