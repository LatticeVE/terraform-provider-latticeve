terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  # endpoint defaults to LATTICEVE_ENDPOINT or http://127.0.0.1:8080
  # api_key defaults to LATTICEVE_API_KEY
}

variable "project_name" {
  type    = string
  default = "demo"
}

variable "zone_name" {
  type    = string
  default = "default"
}

resource "latticeve_account" "demo" {
  name = "${var.project_name}-account"
}

resource "latticeve_project" "demo" {
  account_id = latticeve_account.demo.id
  name       = var.project_name

  quotas = {
    instances     = 10
    vcpus         = 40
    memory_bytes  = 85899345920
    storage_bytes = 5497558138880
  }
}

resource "latticeve_zone" "demo" {
  name        = var.zone_name
  description = "Terraform demo zone"
}

resource "latticeve_storage_pool" "local" {
  zone_id        = latticeve_zone.demo.id
  name           = "local"
  backend        = "directory"
  capacity_bytes = 10737418240

  backend_config {
    path = "/var/lib/latticeve/pools/local"
  }
}

resource "latticeve_template" "ubuntu" {
  name                 = "ubuntu-24.04"
  image_ref            = "https://cloud-images.ubuntu.com/noble/current/noble-server-cloudimg-amd64.img"
  os_type              = "linux"
  minimum_cpus         = 1
  minimum_memory_bytes = 1073741824
}

resource "latticeve_instance_type" "small" {
  name            = "small"
  cpus            = 1
  memory_bytes    = 1073741824
  root_disk_bytes = 10737418240
}

resource "latticeve_network_offering" "l2" {
  name          = "l2"
  topology      = "l2"
  ipv4_enabled  = true
  ipv6_enabled  = false
  dhcp4_enabled = true
  dhcp6_enabled = false
  ra_enabled    = false
}

resource "latticeve_ssh_key" "ops" {
  project_id = latticeve_project.demo.id
  name       = "ops"
}

resource "latticeve_vpc" "main" {
  project_id = latticeve_project.demo.id
  zone_id    = latticeve_zone.demo.id
  name       = "main"
  cidr       = "10.10.0.0/24"
}

resource "latticeve_network" "app" {
  project_id  = latticeve_project.demo.id
  zone_id     = latticeve_zone.demo.id
  offering_id = latticeve_network_offering.l2.id
  vpc_id      = latticeve_vpc.main.id
  name        = "app"
  ipv4_cidr   = "10.10.1.0/24"
}

resource "latticeve_vm" "web" {
  project_id      = latticeve_project.demo.id
  name            = "web"
  template_id     = latticeve_template.ubuntu.id
  offering_id     = latticeve_instance_type.small.id
  network_id      = latticeve_network.app.id
  storage_pool_id = latticeve_storage_pool.local.id
  ssh_key_ids     = [latticeve_ssh_key.ops.id]
}

resource "latticeve_volume" "data" {
  project_id = latticeve_project.demo.id
  zone_id    = latticeve_zone.demo.id
  name       = "data"
  size_bytes = 1073741824
  vm_id      = latticeve_vm.web.id
}

resource "latticeve_security_group" "web" {
  project_id  = latticeve_project.demo.id
  name        = "web"
  description = "Web traffic"
}

resource "latticeve_security_group_rule" "https" {
  project_id        = latticeve_project.demo.id
  security_group_id = latticeve_security_group.web.id
  direction         = "ingress"
  priority          = 100
  action            = "allow"
  protocol          = "tcp"
  remote_cidr       = "0.0.0.0/0"
  port_start        = 443
  port_end          = 443
}

output "vm_id" {
  value = latticeve_vm.web.id
}

output "volume_id" {
  value = latticeve_volume.data.id
}
