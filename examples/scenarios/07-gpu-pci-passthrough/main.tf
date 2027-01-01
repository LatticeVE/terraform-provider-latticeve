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

variable "host_id" {
  type        = string
  description = "KVM compute host UUID with IOMMU/VFIO enabled."
}

variable "pci_device_id" {
  type        = string
  description = "Discovered host PCI/GPU device UUID to enable for passthrough and attach."
}

variable "offering_id" {
  type = string
}

variable "template_id" {
  type        = string
  description = "Ready KVM (raw) template UUID."
}

variable "network_id" {
  type = string
}

variable "storage_pool_id" {
  type = string
}

variable "name_prefix" {
  type    = string
  default = "tf-gpu"
}

data "latticeve_host_pci_devices" "host" {
  zone_id = var.zone_id
  host_id = var.host_id
}

resource "latticeve_host_pci_device" "gpu" {
  zone_id             = var.zone_id
  host_id             = var.host_id
  device_id           = var.pci_device_id
  passthrough_enabled = true
}

data "latticeve_pci_devices" "available" {
  project_id     = var.project_id
  zone_id        = var.zone_id
  host_id        = var.host_id
  available_only = true
  depends_on     = [latticeve_host_pci_device.gpu]
}

resource "latticeve_vm" "gpu_worker" {
  project_id      = var.project_id
  name            = "${var.name_prefix}-vm"
  template_id     = var.template_id
  offering_id     = var.offering_id
  network_id      = var.network_id
  storage_pool_id = var.storage_pool_id
}

resource "latticeve_vm_pci_device" "attach" {
  project_id    = var.project_id
  vm_id         = latticeve_vm.gpu_worker.id
  pci_device_id = latticeve_host_pci_device.gpu.device_id
}

output "vm_id" {
  value = latticeve_vm.gpu_worker.id
}

output "attached_pci_device_id" {
  value = latticeve_vm_pci_device.attach.pci_device_id
}
