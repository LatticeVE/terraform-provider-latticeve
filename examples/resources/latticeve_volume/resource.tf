# Blank data volume attached to a VM
resource "latticeve_volume" "data" {
  project_id      = latticeve_project.example.id
  zone_id         = latticeve_zone.example.id
  storage_pool_id = latticeve_storage_pool.nfs.id
  name            = "app-data"
  size_bytes      = 21474836480 # 20 GiB
  format          = "qcow2"
  vm_id           = latticeve_vm.web.id
  device_name     = "vdb"
}

# Volume cloned from an existing ready snapshot
resource "latticeve_volume" "restored" {
  project_id         = latticeve_project.example.id
  name               = "app-data-restored"
  source_snapshot_id = latticeve_volume_snapshot.data.id
  size_bytes         = 42949672960 # 40 GiB (grow-only)
}
