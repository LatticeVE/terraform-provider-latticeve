resource "latticeve_vpn_tunnel" "branch" {
  project_id      = latticeve_project.example.id
  vpc_id          = latticeve_vpc.main.id
  name            = "branch-office"
  protocol        = "ipsec"
  peer_gateway_ip = "203.0.113.50"
  peer_cidr       = "192.168.50.0/24"
  ike_policy      = "aes256-sha256-modp2048"
  esp_policy      = "aes256-sha256"
  pre_shared_key  = var.vpn_psk
}
