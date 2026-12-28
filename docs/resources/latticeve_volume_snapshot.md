---
page_title: "latticeve_volume_snapshot Resource"
description: "Manages a LatticeVE volume snapshot."
---

# latticeve_volume_snapshot

Manages a host-side copy of a LatticeVE data volume. Creation is asynchronous: the provider polls until the snapshot reaches `ready` and fails with the controller's bounded error if it enters `error`. Deleting waits until the snapshot is no longer listed.

## Example Usage

```hcl
resource "latticeve_volume_snapshot" "data" {
  project_id  = var.project_id
  volume_id   = latticeve_volume.data.id
  name        = "data-before-upgrade"
  description = "Nightly backup"
}

resource "latticeve_volume" "restored" {
  project_id         = var.project_id
  name               = "data-restored"
  source_snapshot_id = latticeve_volume_snapshot.data.id
  size_bytes         = 20 * 1024 * 1024 * 1024 # optional; may grow, not shrink
}
```

## Argument Reference

- `project_id` (Required, ForceNew) Project UUID.
- `volume_id` (Required, ForceNew) Source volume UUID.
- `name` (Required, ForceNew) Snapshot name (up to 128 characters).
- `description` (Optional, ForceNew) Snapshot description (up to 1024 characters).

## Attributes Reference

- `id` — Snapshot UUID.
- `size_bytes` — Snapshot size in bytes.
- `format` — Snapshot artifact format (`raw` or `qcow2`).
- `host_id` — Host storing the snapshot artifact.
- `storage_pool_id` — Storage pool storing the snapshot artifact.
- `state` — Snapshot state (`creating`, `ready`, `error`, `deleting`, `deleted`).
- `error` — Bounded error from a failed snapshot operation.
- `created_at` — Creation timestamp.

## Notes

- Running VMs are paused while the artifact is copied; no guest memory is captured.
- Clones must use the same zone and storage pool as the snapshot.
- Snapshot artifacts live on the storage pool and consume project storage quota.
