# Shared NFS storage pool
resource "latticeve_storage_pool" "nfs" {
  zone_id        = latticeve_zone.example.id
  name           = "shared-nfs"
  backend        = "nfs"
  shared         = true
  capacity_bytes = 2199023255552 # 2 TiB

  backend_config {
    server        = "10.88.0.10"
    export_path   = "/srv/nfs/latticeve-vms"
    path          = "/var/lib/latticeve/pools/shared-nfs"
    mount_options = "nfsvers=4.2,soft"
  }
}

# Local directory storage pool
resource "latticeve_storage_pool" "local" {
  zone_id        = latticeve_zone.example.id
  name           = "local-nvme"
  backend        = "directory"
  capacity_bytes = 1099511627776 # 1 TiB

  backend_config {
    path = "/var/lib/latticeve/pools/local-nvme"
  }
}
