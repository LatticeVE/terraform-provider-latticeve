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

variable "name_prefix" {
  type    = string
  default = "tf-net-adv"
}

variable "provider_network_id" {
  type        = string
  default     = ""
  description = "Optional external provider network UUID to test floating IP and port forwarding."
}

variable "enable_edge_routing" {
  type        = bool
  default     = false
  description = "Enable site-to-site VPN tunnel and BGP peer resources."
}

resource "latticeve_vpc" "a" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = "${var.name_prefix}-vpc-a"
  cidr       = "10.224.0.0/16"
}

resource "latticeve_vpc" "b" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = "${var.name_prefix}-vpc-b"
  cidr       = "10.225.0.0/16"
}

resource "latticeve_network" "a" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.a.id
  topology     = "routed"
  name         = "${var.name_prefix}-sub-a"
  ipv4_cidr    = "10.224.1.0/24"
  ipv4_gateway = "10.224.1.1"
}

resource "latticeve_network" "b" {
  project_id   = var.project_id
  zone_id      = var.zone_id
  vpc_id       = latticeve_vpc.b.id
  topology     = "routed"
  name         = "${var.name_prefix}-sub-b"
  ipv4_cidr    = "10.225.1.0/24"
  ipv4_gateway = "10.225.1.1"
}

resource "latticeve_vpc_peering" "ab" {
  project_id = var.project_id
  zone_id    = var.zone_id
  name       = "${var.name_prefix}-peering"
  vpc_a_id   = latticeve_vpc.a.id
  vpc_b_id   = latticeve_vpc.b.id
}

resource "latticeve_vpc_route" "a_to_onprem" {
  project_id       = var.project_id
  vpc_id           = latticeve_vpc.a.id
  destination_cidr = "192.168.250.0/24"
  next_hop         = "10.224.1.254"
  depends_on       = [latticeve_network.a]
}

resource "latticeve_security_group" "web" {
  project_id  = var.project_id
  name        = "${var.name_prefix}-sg"
  description = "Ingress HTTPS and SSH"
}

resource "latticeve_security_group_rule" "https" {
  project_id        = var.project_id
  security_group_id = latticeve_security_group.web.id
  direction         = "ingress"
  action            = "allow"
  protocol          = "tcp"
  port_start        = 443
  port_end          = 443
  remote_cidr       = "0.0.0.0/0"
  priority          = 100
}

resource "latticeve_security_group_rule" "egress_all" {
  project_id        = var.project_id
  security_group_id = latticeve_security_group.web.id
  direction         = "egress"
  action            = "allow"
  protocol          = "any"
  remote_cidr       = "0.0.0.0/0"
  priority          = 200
}

resource "latticeve_load_balancer" "web" {
  project_id = var.project_id
  vpc_id     = latticeve_vpc.a.id
  name       = "${var.name_prefix}-lb"
  vip        = "10.224.1.10"
  protocol   = "tcp"
  vip_port   = 443

  backends {
    ip   = "10.224.1.21"
    port = 8443
  }

  backends {
    ip   = "10.224.1.22"
    port = 8443
  }

  depends_on = [latticeve_network.a]
}

resource "latticeve_vpc_dns_record" "lb" {
  project_id   = var.project_id
  vpc_id       = latticeve_vpc.a.id
  hostname     = "api.${var.name_prefix}.internal"
  ip_addresses = [latticeve_load_balancer.web.vip]
}

resource "latticeve_floating_ip" "web" {
  count               = var.provider_network_id != "" ? 1 : 0
  project_id          = var.project_id
  zone_id             = var.zone_id
  provider_network_id = var.provider_network_id
}

resource "latticeve_port_forwarding" "https" {
  count          = var.provider_network_id != "" ? 1 : 0
  project_id     = var.project_id
  floating_ip_id = latticeve_floating_ip.web[0].id
  name           = "${var.name_prefix}-pf-https"
  protocol       = "tcp"
  public_port    = 443
  target_ip      = latticeve_load_balancer.web.vip
  private_port   = 443
}

resource "latticeve_vpn_tunnel" "site" {
  count                  = var.enable_edge_routing ? 1 : 0
  project_id             = var.project_id
  vpc_id                 = latticeve_vpc.a.id
  name                   = "${var.name_prefix}-vpn"
  protocol               = "ipsec"
  peer_gateway_ip        = "203.0.113.10"
  peer_cidr              = "192.168.250.0/24"
  pre_shared_key         = "replace-with-strong-secret"
  pre_shared_key_version = "1"
}

resource "latticeve_bgp_peer" "edge" {
  count             = var.enable_edge_routing ? 1 : 0
  project_id        = var.project_id
  vpc_id            = latticeve_vpc.a.id
  name              = "${var.name_prefix}-bgp"
  peer_ip           = "203.0.113.1"
  local_asn         = 65100
  peer_asn          = 65001
  advertise_subnets = true
  hold_time_seconds = 90
}

output "peering_id" {
  value = latticeve_vpc_peering.ab.id
}

output "load_balancer_vip" {
  value = latticeve_load_balancer.web.vip
}
