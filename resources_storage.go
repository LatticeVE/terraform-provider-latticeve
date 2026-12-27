package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceVolume() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the volume."),
		field(kindString, "zone_id").required().forceNew().desc("Zone UUID."),
		field(kindString, "name").required().forceNew().desc("Volume name."),
		field(kindString, "storage_pool_id").optional().computed().forceNew().desc("Storage pool UUID. Omit for automatic placement."),
		field(kindInt, "size_bytes").required().validateWith(validateVolumeSize).desc("Volume size in bytes (minimum 1 GiB, multiple of 512). Resize is grow-only."),
		field(kindString, "format").optional().forceNew().defaultVal("raw").validateWith(validation.StringInSlice([]string{"raw", "qcow2"}, false)).desc("Volume format: raw or qcow2."),
		field(kindString, "vm_id").optional().skipCreate().desc("Optional VM UUID to attach the volume to."),
		field(kindString, "device_name").optional().skipCreate().validateWith(validateDeviceName).desc("Optional device name (vdb-vdz) for attachment."),
		field(kindString, "attached_vm_id").computed().desc("VM UUID the volume is attached to."),
		field(kindString, "state").computed().desc("Volume state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Manages a LatticeVE standalone data volume and optional instance attachment.",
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
			if desiredVM != "" {
				attach := map[string]any{"vm_id": desiredVM}
				if desiredDevice != "" {
					attach["device_name"] = desiredDevice
				}
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/attach", d), attach, nil); err != nil {
					return err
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
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/resize", d), map[string]any{"size_bytes": d.Get("size_bytes").(int)}, nil); err != nil {
					return err
				}
			}
			oldVMRaw, newVMRaw := d.GetChange("vm_id")
			oldDeviceRaw, newDeviceRaw := d.GetChange("device_name")
			oldVM, newVM := toString(oldVMRaw), toString(newVMRaw)
			oldDevice, newDevice := toString(oldDeviceRaw), toString(newDeviceRaw)
			if oldVM != "" && (oldVM != newVM || oldDevice != newDevice) {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil); err != nil && !isNotFound(err) {
					return err
				}
			}
			if newVM != "" && (oldVM != newVM || oldDevice != newDevice) {
				attach := map[string]any{"vm_id": newVM}
				if newDevice != "" {
					attach["device_name"] = newDevice
				}
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/attach", d), attach, nil); err != nil {
					return err
				}
			}
			return nil
		},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if attached := toString(d.Get("attached_vm_id")); attached != "" {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/volumes/{id}/detach", d), nil, nil); err != nil && !isNotFound(err) {
					return err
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
