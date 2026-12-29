resource "latticeve_volume_snapshot" "data" {
  project_id  = latticeve_project.example.id
  volume_id   = latticeve_volume.data.id
  name        = "data-before-upgrade"
  description = "Nightly backup"
}

resource "latticeve_volume" "restored" {
  project_id         = latticeve_project.example.id
  name               = "data-restored"
  source_snapshot_id = latticeve_volume_snapshot.data.id
  size_bytes         = 21474836480 # optional; may grow, not shrink
}
