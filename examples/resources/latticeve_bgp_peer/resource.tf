resource "latticeve_bgp_peer" "core_router" {
  project_id        = latticeve_project.example.id
  vpc_id            = latticeve_vpc.main.id
  name              = "core-router-1"
  local_asn         = 65001
  peer_asn          = 65000
  peer_ip           = "192.0.2.254"
  hold_time_seconds = 90
  advertise_subnets = true
}
