package main

import (
	"context"
	"fmt"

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
		field(kindString, "device_name").optional().skipCreate().validateWith(validateDeviceName).desc("Optional device name (vdb-vdz) for attachment."),
		field(kindString, "attached_vm_id").computed().desc("VM UUID the volume is attached to."),
		field(kindString, "state").computed().desc("Volume state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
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
			d.SetId(toString(volume["id"]))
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
				if obj, err := unwrapObject(attachData, "volume"); err == nil {
					if _, err := waitVolumeIfTransitional(ctx, client, d, obj); err != nil {
						return err
					}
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
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/resize", d), map[string]any{"size_bytes": d.Get("size_bytes").(int)}, nil)
				if err != nil {
					return err
				}
				if obj, err := unwrapObject(data, "volume"); err == nil {
					if _, err := waitVolumeIfTransitional(ctx, client, d, obj); err != nil {
						return err
					}
				}
			}
			oldVMRaw, newVMRaw := d.GetChange("vm_id")
			oldDeviceRaw, newDeviceRaw := d.GetChange("device_name")
			oldVM, newVM := toString(oldVMRaw), toString(newVMRaw)
			oldDevice, newDevice := toString(oldDeviceRaw), toString(newDeviceRaw)
			if oldVM != "" && (oldVM != newVM || oldDevice != newDevice) {
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil)
				if err != nil && !isNotFound(err) {
					return err
				}
				if err == nil {
					if obj, unwrapErr := unwrapObject(data, "volume"); unwrapErr == nil {
						if _, err := waitVolumeIfTransitional(ctx, client, d, obj); err != nil {
							return err
						}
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
				if obj, unwrapErr := unwrapObject(data, "volume"); unwrapErr == nil {
					if _, err := waitVolumeIfTransitional(ctx, client, d, obj); err != nil {
						return err
					}
				}
			}
			return nil
		},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if attached := toString(d.Get("attached_vm_id")); attached != "" {
				data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil)
				if err != nil && !isNotFound(err) {
					return err
				}
				if err == nil {
					if obj, unwrapErr := unwrapObject(data, "volume"); unwrapErr == nil {
						if _, err := waitVolumeIfTransitional(ctx, client, d, obj); err != nil {
							return err
						}
					}
				}
			}
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}", d)); err != nil && !isNotFound(err) {
				return err
			}
			return nil
		},
		importFields: []string{"project_id"},
	})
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
