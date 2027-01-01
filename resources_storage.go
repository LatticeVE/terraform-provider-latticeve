package main

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceVolume() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the volume."),
		field(kindString, "zone_id").optional().computed().forceNew().desc("Zone UUID. Defaults from source_snapshot_id when cloning."),
		field(kindString, "name").required().forceNew().desc("Volume name."),
		field(kindString, "storage_pool_id").optional().computed().forceNew().desc("Storage pool UUID. Omit for automatic placement; clones must use the snapshot's pool."),
		field(kindString, "source_snapshot_id").optional().forceNew().validateWith(validateUUIDString).desc("Ready volume snapshot UUID to clone into this volume."),
		field(kindInt, "size_bytes").optional().computed().validateWith(validateVolumeSize).desc("Volume size in bytes (minimum 1 GiB, multiple of 512). Defaults from the source snapshot when cloning. Resize is grow-only."),
		field(kindString, "format").optional().forceNew().defaultVal("raw").validateWith(validation.StringInSlice([]string{"raw", "qcow2"}, false)).desc("Volume format: raw or qcow2."),
		field(kindString, "vm_id").optional().skipCreate().desc("Optional VM UUID to attach the volume to (running KVM instances hotplug asynchronously)."),
		field(kindString, "device_name").optional().computed().skipCreate().validateWith(validateDeviceName).desc("Optional device name (vdb-vdz) for attachment."),
		field(kindString, "attached_vm_id").computed().desc("VM UUID the volume is attached to."),
		field(kindString, "state").computed().desc("Volume state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description: "Manages a LatticeVE standalone data volume, optional snapshot clone, and optional instance attachment.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desiredVM := toString(d.Get("vm_id"))
			desiredDevice := toString(d.Get("device_name"))
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes", d), payload, nil)
			if err != nil {
				return err
			}
			volume, err := unwrapObject(data, "volume")
			if err != nil {
				return err
			}
			id, err := requireResourceID(volume, "volume")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, volume); err != nil {
				return err
			}
			if _, err := waitVolumeIfTransitional(ctx, client, d, volume); err != nil {
				return err
			}
			if desiredVM != "" {
				attach := map[string]any{"vm_id": desiredVM}
				if desiredDevice != "" {
					attach["device_name"] = desiredDevice
				}
				attachData, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/attach", d), attach, nil)
				if err != nil {
					return err
				}
				obj, err := unwrapObject(attachData, "volume")
				if err != nil {
					return fmt.Errorf("attach volume: %w", err)
				}
				settled, err := waitVolumeIfTransitional(ctx, client, d, obj)
				if err != nil {
					return err
				}
				if gotVM := toString(settled["attached_vm_id"]); gotVM != desiredVM {
					return fmt.Errorf("volume %s attach failed: expected attached_vm_id=%q, settled state=%q attached_vm_id=%q", d.Id(), desiredVM, toString(settled["state"]), gotVM)
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/volumes"),
		readWrapper: "volumes",
		afterRead: func(ctx context.Context, d *schema.ResourceData, client *Client, obj map[string]any) error {
			attached := toString(obj["attached_vm_id"])
			if err := d.Set("vm_id", attached); err != nil {
				return err
			}
			if err := d.Set("attached_vm_id", attached); err != nil {
				return err
			}
			return nil
		},
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if d.HasChange("size_bytes") {
				targetSize := d.Get("size_bytes").(int)
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/resize", d), map[string]any{"size_bytes": targetSize}, nil)
				if err != nil {
					return err
				}
				obj, err := unwrapObject(data, "volume")
				if err != nil {
					return fmt.Errorf("resize volume: %w", err)
				}
				settled, err := waitVolumeIfTransitional(ctx, client, d, obj)
				if err != nil {
					return err
				}
				gotSize, sizeErr := toInt64(settled["size_bytes"])
				if sizeErr != nil || int(gotSize) < targetSize {
					return fmt.Errorf("volume %s resize failed: expected size_bytes>=%d, settled state=%q size_bytes=%v", d.Id(), targetSize, toString(settled["state"]), settled["size_bytes"])
				}
			}
			oldVMRaw, newVMRaw := d.GetChange("vm_id")
			oldDeviceRaw, newDeviceRaw := d.GetChange("device_name")
			oldVM, newVM := toString(oldVMRaw), toString(newVMRaw)
			oldDevice, newDevice := toString(oldDeviceRaw), toString(newDeviceRaw)
			if oldVM != "" && (oldVM != newVM || oldDevice != newDevice) {
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil)
				if err != nil {
					if !isNotFound(err) {
						return err
					}
				} else {
					obj, err := unwrapObject(data, "volume")
					if err != nil {
						return fmt.Errorf("detach volume: %w", err)
					}
					settled, err := waitVolumeIfTransitional(ctx, client, d, obj)
					if err != nil {
						return err
					}
					if gotVM := toString(settled["attached_vm_id"]); gotVM != "" {
						return fmt.Errorf("volume %s detach failed: settled state=%q still attached to VM %q", d.Id(), toString(settled["state"]), gotVM)
					}
				}
			}
			if newVM != "" && (oldVM != newVM || oldDevice != newDevice) {
				attach := map[string]any{"vm_id": newVM}
				if newDevice != "" {
					attach["device_name"] = newDevice
				}
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/attach", d), attach, nil)
				if err != nil {
					return err
				}
				obj, err := unwrapObject(data, "volume")
				if err != nil {
					return fmt.Errorf("attach volume: %w", err)
				}
				settled, err := waitVolumeIfTransitional(ctx, client, d, obj)
				if err != nil {
					return err
				}
				if gotVM := toString(settled["attached_vm_id"]); gotVM != newVM {
					return fmt.Errorf("volume %s attach failed: expected attached_vm_id=%q, settled state=%q attached_vm_id=%q", d.Id(), newVM, toString(settled["state"]), gotVM)
				}
			}
			return nil
		},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if attached := toString(d.Get("attached_vm_id")); attached != "" {
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil)
				if err != nil {
					if !isNotFound(err) {
						return err
					}
				} else {
					obj, err := unwrapObject(data, "volume")
					if err != nil {
						return fmt.Errorf("detach volume: %w", err)
					}
					settled, err := waitVolumeIfTransitional(ctx, client, d, obj)
					if err != nil {
						return err
					}
					if gotVM := toString(settled["attached_vm_id"]); gotVM != "" {
						return fmt.Errorf("volume %s detach before delete failed: settled state=%q still attached to VM %q", d.Id(), toString(settled["state"]), gotVM)
					}
				}
			}
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}", d)); err != nil {
				if isNotFound(err) {
					return nil
				}
				return err
			}
			return waitForListedDeletion(ctx, client, resolvePath("/api/v1/projects/{project_id}/volumes", d), "volumes", d.Id())
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
	})
	res.CustomizeDiff = func(_ context.Context, d *schema.ResourceDiff, _ any) error {
		if d.Id() == "" || !d.HasChange("size_bytes") {
			return nil
		}
		oldRaw, newRaw := d.GetChange("size_bytes")
		oldSize, errOld := toInt64(oldRaw)
		newSize, errNew := toInt64(newRaw)
		if errOld == nil && errNew == nil && oldSize > 0 && newSize > 0 && newSize < oldSize {
			return fmt.Errorf("size_bytes cannot be decreased from %d to %d (volume resize is grow-only)", oldSize, newSize)
		}
		return nil
	}
	return res
}

func resourceVolumeSnapshot() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the volume snapshot."),
		field(kindString, "volume_id").required().forceNew().validateWith(validateUUIDString).desc("Volume UUID to snapshot."),
		field(kindString, "name").required().forceNew().desc("Snapshot name."),
		field(kindString, "description").optional().forceNew().validateWith(validateText(1024, false)).desc("Snapshot description."),
		field(kindInt, "size_bytes").computed().desc("Snapshot size in bytes."),
		field(kindString, "format").computed().desc("Snapshot artifact format."),
		field(kindString, "host_id").computed().desc("Host storing the snapshot artifact."),
		field(kindString, "storage_pool_id").computed().desc("Storage pool storing the snapshot artifact."),
		field(kindString, "error").computed().desc("Last snapshot operation error."),
		field(kindString, "policy_id").computed().desc("Snapshot policy UUID if created by a scheduled policy."),
		field(kindString, "state").computed().desc("Snapshot state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE volume snapshot and waits for the host-side artifact copy.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/volume-snapshots"),
		createWrapper: "snapshot",
		postCreate: func(ctx context.Context, d *schema.ResourceData, client *Client, data, payload map[string]any) error {
			obj, err := unwrapObject(data, "snapshot")
			if err != nil {
				return err
			}
			if _, err := waitVolumeSnapshotState(ctx, client, d, obj, true); err != nil {
				return err
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/volume-snapshots"),
		readWrapper: "snapshots",
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/volume-snapshots/{id}", d)); err != nil && !isNotFound(err) {
				return err
			}
			return waitForListedDeletion(ctx, client, resolvePath("/api/v1/projects/{project_id}/volume-snapshots", d), "snapshots", d.Id())
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
	})
}

func waitVolumeSnapshotState(ctx context.Context, client *Client, d *schema.ResourceData, obj map[string]any, created bool) (map[string]any, error) {
	state := toString(obj["state"])
	if state == "error" {
		detail := toString(obj["error"])
		if detail == "" {
			detail = "the controller reported an unspecified snapshot error"
		}
		return nil, fmt.Errorf("volume snapshot failed: %s", detail)
	}
	if state != "creating" {
		return obj, nil
	}
	return waitForSnapshotReady(ctx, client, resolvePath("/api/v1/projects/{project_id}/volume-snapshots", d), "snapshots", d.Id(), false)
}

func resourceVMSnapshot() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the VM snapshot."),
		field(kindString, "vm_id").required().forceNew().validateWith(validateUUIDString).desc("VM UUID to snapshot."),
		field(kindString, "name").required().forceNew().desc("Snapshot name."),
		field(kindString, "description").optional().forceNew().validateWith(validateText(1024, false)).desc("Snapshot description."),
		field(kindBool, "include_memory").optional().forceNew().defaultVal(false).desc("Include VM memory in the snapshot. Unsupported by the controller and rejected when true."),
		field(kindBool, "quiesce").optional().forceNew().defaultVal(false).desc("Freeze guest filesystems on KVM while copying disks."),
		field(kindInt, "size_bytes").computed().desc("Total snapshot size in bytes."),
		field(kindString, "host_id").computed().desc("Host storing the snapshot artifacts."),
		field(kindListObject, "disks").computed().elem(
			field(kindString, "kind").computed(),
			field(kindString, "disk_id").computed(),
			field(kindString, "volume_id").computed(),
			field(kindString, "device_name").computed(),
			field(kindString, "format").computed(),
			field(kindInt, "size_bytes").computed(),
			field(kindString, "storage_pool_id").computed(),
		).desc("Root and data disks captured by the VM snapshot."),
		field(kindString, "error").computed().desc("Last snapshot operation error."),
		field(kindString, "policy_id").computed().desc("Snapshot policy UUID if created by a scheduled policy."),
		field(kindString, "state").computed().desc("Snapshot state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE VM snapshot (root plus attached data volumes) and waits for completion.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vm-snapshots"),
		createWrapper: "snapshot",
		postCreate: func(ctx context.Context, d *schema.ResourceData, client *Client, data, payload map[string]any) error {
			obj, err := unwrapObject(data, "snapshot")
			if err != nil {
				return err
			}
			if _, err := waitVMSnapshotState(ctx, client, d, obj); err != nil {
				return err
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/vm-snapshots"),
		readWrapper: "snapshots",
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/vm-snapshots/{id}", d)); err != nil && !isNotFound(err) {
				return err
			}
			return waitForListedDeletion(ctx, client, resolvePath("/api/v1/projects/{project_id}/vm-snapshots", d), "snapshots", d.Id())
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
	})
}

func waitVMSnapshotState(ctx context.Context, client *Client, d *schema.ResourceData, obj map[string]any) (map[string]any, error) {
	state := toString(obj["state"])
	if state == "error" {
		detail := toString(obj["error"])
		if detail == "" {
			detail = "the controller reported an unspecified snapshot error"
		}
		return nil, fmt.Errorf("VM snapshot failed: %s", detail)
	}
	if state != "creating" && state != "reverting" {
		return obj, nil
	}
	return waitForSnapshotReady(ctx, client, resolvePath("/api/v1/projects/{project_id}/vm-snapshots", d), "snapshots", d.Id(), true)
}

func resourceSnapshotPolicy() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the snapshot policy."),
		field(kindString, "name").required().validateWith(validateText(128, true)).desc("Snapshot policy name."),
		field(kindString, "target_type").required().forceNew().validateWith(validation.StringInSlice([]string{"vm", "volume"}, false)).desc("Target resource type: vm or volume."),
		field(kindString, "target_id").required().forceNew().validateWith(validateUUIDString).desc("Target VM or volume UUID."),
		field(kindInt, "interval_minutes").required().validateWith(validation.IntBetween(15, 43200)).desc("Snapshot interval in minutes (15-43200)."),
		field(kindInt, "retention_count").required().validateWith(validation.IntBetween(1, 100)).desc("Maximum number of policy-created snapshots to retain (1-100)."),
		field(kindInt, "retention_days").optional().defaultVal(0).validateWith(validation.IntBetween(0, 3650)).desc("Optional maximum snapshot age in days (0-3650; 0 disables age pruning)."),
		field(kindBool, "quiesce").optional().defaultVal(false).desc("Freeze guest filesystems on KVM while copying VM disks."),
		field(kindBool, "enabled").optional().computed().desc("Whether the snapshot policy is enabled."),
		field(kindString, "last_run_at").computed().desc("Timestamp of the last scheduled run."),
		field(kindString, "next_run_at").computed().desc("Timestamp of the next scheduled run."),
		field(kindString, "last_error").computed().desc("Last policy execution error, if any."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE scheduled snapshot retention policy for a VM or volume.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/snapshot-policies"),
		createWrapper: "policy",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/snapshot-policies"),
		readWrapper:   "policies",
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/snapshot-policies/{id}"),
		updateMethod:  "PATCH",
		updateFields:  []string{"name", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled"},
		updateWrapper: "policy",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/snapshot-policies/{id}"),
		importFields:  []string{"project_id"},
	})
}

func resourceBackupTarget() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().normalizeWith(normalizeTrimSpace).validateWith(validateText(128, true)).desc("Backup target name."),
		field(kindString, "description").optional().normalizeWith(normalizeTrimSpace).validateWith(validateText(512, false)).desc("Optional backup target description."),
		field(kindString, "kind").required().forceNew().normalizeWith(normalizeTrimLower).validateWith(validation.StringInSlice([]string{"s3", "nfs"}, false)).desc("Backup target backend kind: s3 or nfs."),
		field(kindBool, "enabled").optional().computed().desc("Whether this backup target is enabled."),
		field(kindBool, "is_default").optional().computed().desc("Set as the default backup target."),
		field(kindString, "s3_endpoint").optional().normalizeWith(normalizeS3Endpoint).desc("S3-compatible endpoint URL (http:// or https://). Trailing slashes are trimmed to match the controller."),
		field(kindString, "s3_region").optional().computed().normalizeWith(normalizeTrimSpace).desc("S3 region (defaults to us-east-1)."),
		field(kindString, "s3_bucket").optional().normalizeWith(normalizeTrimSpace).desc("S3 bucket name."),
		field(kindString, "s3_prefix").optional().normalizeWith(normalizeS3Prefix).desc("Optional S3 key prefix. Leading and trailing slashes are trimmed to match the controller."),
		field(kindString, "s3_access_key_id").optional().normalizeWith(normalizeTrimSpace).desc("S3 access key ID."),
		field(kindString, "s3_secret_access_key").optional().sensitive().writeOnly().desc("S3 secret access key. Write-only; not stored in Terraform state. Omit on update to preserve the existing secret."),
		field(kindString, "s3_secret_access_key_version").optional().notSent().desc("Arbitrary version tag; change to rotate the write-only s3_secret_access_key."),
		field(kindBool, "s3_force_path_style").optional().computed().desc("Use path-style S3 addressing (recommended for MinIO)."),
		field(kindBool, "s3_insecure_skip_verify").optional().computed().desc("Skip TLS certificate verification for the S3 endpoint."),
		field(kindString, "s3_ca_cert_pem").optional().writeOnly().desc("Optional PEM-encoded CA bundle for verifying the S3 endpoint TLS certificate. Write-only; not stored in Terraform state. Omit on update to preserve the stored certificate; set to an empty string to clear it."),
		field(kindString, "s3_ca_cert_pem_version").optional().notSent().desc("Arbitrary version tag; change to rotate the write-only s3_ca_cert_pem."),
		field(kindString, "nfs_server").optional().normalizeWith(normalizeTrimSpace).desc("NFS server hostname or IP address."),
		field(kindString, "nfs_export_path").optional().normalizeWith(normalizeCleanAbsPath).desc("NFS export path (absolute path). Path is cleaned to match the controller."),
		field(kindString, "nfs_mount_options").optional().normalizeWith(normalizeTrimSpace).desc("Optional NFS mount options."),
		field(kindString, "nfs_local_path").optional().normalizeWith(normalizeCleanAbsPath).desc("Mounted local NFS directory on the controller and host agents (required when kind is nfs). Path is cleaned to match the controller."),
		field(kindBool, "has_secret_key").computed().desc("True when an S3 secret access key is stored."),
		field(kindBool, "has_ca_cert").computed().desc("True when a custom S3 CA certificate bundle is stored."),
		field(kindString, "last_tested_at").computed().desc("Timestamp of the last connectivity test."),
		field(kindBool, "last_test_ok").computed().desc("Result of the last connectivity test."),
		field(kindString, "last_test_message").computed().desc("Message from the last connectivity test."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a cluster-wide off-cluster backup target (S3-compatible object store or dedicated NFS export).",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/backup-targets"),
		createWrapper: "backup_target",
		readPath:      pathTemplate("/api/v1/backup-targets/{id}"),
		readWrapper:   "backup_target",
		readSingle:    true,
		updatePath:    pathTemplate("/api/v1/backup-targets/{id}"),
		updateMethod:  "PATCH",
		updateWrapper: "backup_target",
		updateFields: []string{
			"name", "description", "enabled", "is_default",
			"s3_endpoint", "s3_region", "s3_bucket", "s3_prefix",
			"s3_access_key_id", "s3_secret_access_key", "s3_force_path_style",
			"s3_insecure_skip_verify", "s3_ca_cert_pem",
			"nfs_server", "nfs_export_path", "nfs_mount_options", "nfs_local_path",
		},
		deletePath: pathTemplate("/api/v1/backup-targets/{id}"),
	})
}

func resourceBackupPolicy() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the backup policy."),
		field(kindString, "name").required().validateWith(validateText(128, true)).desc("Backup policy name."),
		field(kindString, "source_type").required().forceNew().validateWith(validation.StringInSlice([]string{"vm", "volume", "k3s_cluster"}, false)).desc("Source resource type: vm, volume, or k3s_cluster."),
		field(kindString, "source_id").required().forceNew().validateWith(validateUUIDString).desc("Source VM, volume, or K3s cluster UUID."),
		field(kindString, "backup_target_id").optional().inputOnly().validateWith(validateUUIDString).desc("Off-cluster backup target UUID. Omit on create to use the default enabled target; removing an explicit value on update switches back to the current default enabled target."),
		field(kindString, "resolved_backup_target_id").computed().jsonName("backup_target_id").desc("Effective off-cluster backup target UUID resolved by the controller."),
		field(kindInt, "interval_minutes").required().validateWith(validation.IntBetween(15, 43200)).desc("Backup interval in minutes (15-43200)."),
		field(kindInt, "retention_count").optional().defaultVal(7).validateWith(validation.IntBetween(1, 100)).desc("Maximum number of policy-created backups to retain (1-100)."),
		field(kindInt, "retention_days").optional().defaultVal(0).validateWith(validation.IntBetween(0, 3650)).desc("Optional maximum backup age in days (0-3650; 0 disables age pruning)."),
		field(kindBool, "quiesce").optional().defaultVal(false).desc("Freeze guest filesystems on KVM while backing up VM disks."),
		field(kindBool, "enabled").optional().computed().desc("Whether the backup policy is enabled."),
		field(kindString, "last_run_at").computed().desc("Timestamp of the last scheduled run."),
		field(kindString, "next_run_at").computed().desc("Timestamp of the next scheduled run."),
		field(kindString, "last_error").computed().desc("Last policy execution error, if any."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	cfg := resourceConfig{
		description:   "Manages a LatticeVE scheduled off-cluster backup policy for a VM, data volume, or K3s cluster.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/backup-policies"),
		createWrapper: "backup_policy",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/backup-policies/{id}"),
		readWrapper:   "backup_policy",
		readSingle:    true,
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/backup-policies/{id}"),
		updateMethod:  "PATCH",
		updateFields:  []string{"name", "backup_target_id", "interval_minutes", "retention_count", "retention_days", "quiesce", "enabled"},
		updateWrapper: "backup_policy",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/backup-policies/{id}"),
		importFields:  []string{"project_id"},
	}
	return newResource(cfg)
}
