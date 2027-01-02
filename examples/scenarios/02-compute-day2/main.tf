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
  default = "tf-compute-day2"
}

variable "enable_iso_boot" {
  type    = bool
  default = false
}

variable "iso_source_url" {
  type    = string
  default = "https://repo.almalinux.org/almalinux/10/isos/x86_64/AlmaLinux-10-latest-x86_64-boot.iso"
}

resource "latticeve_vpc" "main" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = "${var.name_prefix}-vpc"
  cidr       = "10.223.0.0/16"
}

resource "latticeve_network" "primary" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.main.id
  topology     = "routed"
  name         = "${var.name_prefix}-primary"
  ipv4_cidr    = "10.223.1.0/24"
  ipv4_gateway = "10.223.1.1"
}

resource "latticeve_network" "secondary" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.main.id
  topology     = "routed"
  name         = "${var.name_prefix}-secondary"
  ipv4_cidr    = "10.223.2.0/24"
  ipv4_gateway = "10.223.2.1"
}

resource "latticeve_vm" "base" {
  project_id      = var.project_id
  name            = "${var.name_prefix}-base"
  template_id     = var.template_id
  offering_id     = var.offering_id
  network_id      = latticeve_network.primary.id
  storage_pool_id = var.storage_pool_id
  firmware        = "uefi"
  root_disk_bytes = 21474836480 # 20 GiB

  data_disk {
    name            = "${var.name_prefix}-inline-data"
    size_bytes      = 2147483648 # 2 GiB
    format          = "raw"
    storage_pool_id = var.storage_pool_id
  }
}

resource "latticeve_vm_nic" "secondary" {
  project_id = var.project_id
  vm_id      = latticeve_vm.base.id
  network_id = latticeve_network.secondary.id
}

resource "latticeve_volume" "source" {
  project_id      = var.project_id
  zone_id         = var.zone_id
  storage_pool_id = var.storage_pool_id
  name            = "${var.name_prefix}-vol-src"
  size_bytes      = 1073741824 # 1 GiB
  format          = "raw"
}

resource "latticeve_volume_snapshot" "source" {
  project_id  = var.project_id
  volume_id   = latticeve_volume.source.id
  name        = "${var.name_prefix}-vol-snap"
  description = "Golden data volume snapshot"
}

resource "latticeve_volume" "cloned" {
  project_id         = var.project_id
  name               = "${var.name_prefix}-vol-clone"
  source_snapshot_id = latticeve_volume_snapshot.source.id
  size_bytes         = 2147483648 # 2 GiB (grow-on-clone)
}

resource "latticeve_vm_snapshot" "base" {
  project_id  = var.project_id
  vm_id       = latticeve_vm.base.id
  name        = "${var.name_prefix}-vm-snap"
  description = "Disk-only VM snapshot"
  quiesce     = false
}

resource "latticeve_vm" "from_snapshot" {
  project_id         = var.project_id
  name               = "${var.name_prefix}-from-snap"
  source_snapshot_id = latticeve_vm_snapshot.base.id
  offering_id        = var.offering_id
  network_id         = latticeve_network.primary.id
}

resource "latticeve_vm" "direct_clone" {
  project_id      = var.project_id
  name            = "${var.name_prefix}-clone"
  source_vm_id    = latticeve_vm.base.id
  offering_id     = var.offering_id
  network_id      = latticeve_network.primary.id
  include_volumes = false
  depends_on      = [latticeve_vm_snapshot.base]
}

resource "latticeve_iso" "installer" {
  count        = var.enable_iso_boot ? 1 : 0
  project_id   = var.project_id
  name         = "${var.name_prefix}-iso"
  source_url   = var.iso_source_url
  os_type      = "linux"
  architecture = "amd64"
  bootable     = true
  firmware     = "uefi"
}

resource "latticeve_vm" "from_iso" {
  count           = var.enable_iso_boot ? 1 : 0
  project_id      = var.project_id
  name            = "${var.name_prefix}-iso-vm"
  iso_id          = latticeve_iso.installer[0].id
  offering_id     = var.offering_id
  network_id      = latticeve_network.primary.id
  storage_pool_id = var.storage_pool_id
  root_disk_bytes = 21474836480 # 20 GiB
}

output "base_vm_id" {
  value = latticeve_vm.base.id
}

output "secondary_nic_mac" {
  value = latticeve_vm_nic.secondary.id
}

output "cloned_volume_id" {
  value = latticeve_volume.cloned.id
}

output "snapshot_clone_vm_id" {
  value = latticeve_vm.from_snapshot.id
}

output "direct_clone_vm_id" {
  value = latticeve_vm.direct_clone.id
}
