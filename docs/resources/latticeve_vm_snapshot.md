---
page_title: "latticeve_vm_snapshot Resource"
description: "Manages a LatticeVE VM snapshot."
---

# latticeve_vm_snapshot

Manages a snapshot of a LatticeVE instance's root disk and attached data volumes. Creation is asynchronous: the provider waits until the snapshot reaches `ready` (or fails with the controller's bounded `error`). Deletion waits until the snapshot is no longer listed.

## Example Usage

```hcl
resource "latticeve_vm_snapshot" "before_upgrade" {
  project_id  = var.project_id
  vm_id       = latticeve_vm.app.id
  name        = "before-upgrade"
  description = "Pre-upgrade checkpoint"
  quiesce     = true
}
```

## Argument Reference

- `project_id` (Required, ForceNew) Project UUID.
- `vm_id` (Required, ForceNew) VM UUID.
- `name` (Required, ForceNew) Snapshot name (up to 128 characters).
- `description` (Optional, ForceNew) Snapshot description (up to 1024 characters).
- `include_memory` (Optional, ForceNew, Default `false`) Memory capture is unsupported by the controller; setting `true` returns an error.
- `quiesce` (Optional, ForceNew, Default `false`) Freeze guest filesystems while copying disks. Supported on KVM; rejected for Firecracker.

## Attributes Reference

- `id` — Snapshot UUID.
- `size_bytes` — Total bytes captured across root and data disks.
- `host_id` — Host storing snapshot artifacts.
- `disks` — List of captured disks with `kind` (`root` or `data`), `disk_id`, `volume_id`, `device_name`, `format`, `size_bytes`, and `storage_pool_id`.
- `state` — Snapshot state (`creating`, `ready`, `reverting`, `error`, `deleting`, `deleted`).
- `error` — Bounded error from a failed snapshot operation.
- `created_at` — Creation timestamp.

## Notes

- Running VMs are paused while artifacts are copied; KVM VMs are resumed automatically.
- Reverting through the API requires the currently attached data volume set to match the snapshot. Running KVM VMs are stopped and restarted after restore; Firecracker VMs must be stopped.
- Snapshot artifacts live on the storage pool and consume project storage quota.
