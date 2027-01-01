package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func pciDeviceAttrs() []attrSpec {
	return []attrSpec{
		field(kindString, "id").computed().desc("PCI device UUID."),
		field(kindString, "host_id").computed().desc("Owning compute host UUID."),
		field(kindString, "host_name").computed().desc("Owning compute host name."),
		field(kindString, "zone_id").computed().desc("Zone UUID."),
		field(kindString, "pci_address").computed().desc("Canonical PCI BDF address (`DDDD:BB:DD.F`)."),
		field(kindString, "vendor_id").computed().desc("4-hex PCI vendor ID."),
		field(kindString, "device_id").computed().desc("4-hex PCI device ID."),
		field(kindString, "pci_class").computed().desc("6-hex PCI class code."),
		field(kindString, "device_type").computed().desc("Device classification (`gpu`, `audio`, `nic`, `storage`, `usb`, `accelerator`, or `other`)."),
		field(kindString, "vendor_name").computed().desc("Human-readable vendor name."),
		field(kindString, "device_name").computed().desc("Human-readable device model name."),
		field(kindInt, "iommu_group").computed().desc("Host IOMMU group ID (`-1` if IOMMU is unavailable)."),
		field(kindString, "driver").computed().desc("Currently bound Linux kernel driver."),
		field(kindBool, "vfio_bound").computed().desc("Whether the device is currently bound to `vfio-pci`."),
		field(kindBool, "passthrough_enabled").computed().desc("Whether an administrator enabled VFIO passthrough for this device."),
		field(kindBool, "present").computed().desc("Whether the device was reported on the latest host heartbeat."),
		field(kindBool, "in_use").computed().desc("Whether the device is currently attached to a VM."),
		field(kindString, "attached_vm_id").computed().desc("Attached VM UUID (masked when attached to another project)."),
		field(kindString, "attached_project_id").computed().desc("Project UUID of the attached VM (masked when attached to another project)."),
		field(kindString, "last_seen_at").computed().desc("Last heartbeat timestamp reporting this device."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Last update timestamp."),
	}
}

func setPCIDeviceFields(d *schema.ResourceData, dev map[string]any) error {
	for _, key := range []string{
		"host_id", "host_name", "zone_id", "pci_address", "vendor_id", "device_id",
		"pci_class", "device_type", "vendor_name", "device_name", "driver",
		"attached_vm_id", "attached_project_id", "last_seen_at", "created_at", "updated_at",
	} {
		if err := d.Set(key, toString(dev[key])); err != nil {
			return err
		}
	}
	if v, ok := dev["iommu_group"].(float64); ok {
		if err := d.Set("iommu_group", int(v)); err != nil {
			return err
		}
	}
	for _, key := range []string{"vfio_bound", "passthrough_enabled", "present", "in_use"} {
		if b, ok := dev[key].(bool); ok {
			if err := d.Set(key, b); err != nil {
				return err
			}
		}
	}
	return nil
}

func findPCIDeviceInList(ctx context.Context, client *Client, path, id string) (map[string]any, error) {
	data, err := client.Get(ctx, path, nil)
	if err != nil {
		return nil, err
	}
	items, err := listItems(data, "pci_devices")
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if strings.EqualFold(toString(item["id"]), id) {
			return item, nil
		}
	}
	return nil, nil
}

func resourceHostPCIDevice() *schema.Resource {
	s := buildSchema([]attrSpec{
		idAttr(),
		field(kindString, "zone_id").required().forceNew().validateWith(validateUUIDString).desc("Zone UUID containing the host."),
		field(kindString, "host_id").required().forceNew().validateWith(validateUUIDString).desc("Host UUID owning the PCI device."),
		field(kindString, "device_id").required().forceNew().validateWith(validateUUIDString).desc("Discovered host PCI device UUID."),
		field(kindBool, "passthrough_enabled").required().desc("Whether VFIO passthrough is enabled for this device."),
		field(kindString, "pci_address").computed().desc("Canonical PCI BDF address (`DDDD:BB:DD.F`)."),
		field(kindString, "vendor_id").computed().desc("4-hex PCI vendor ID."),
		field(kindString, "pci_class").computed().desc("6-hex PCI class code."),
		field(kindString, "device_type").computed().desc("Device classification."),
		field(kindString, "vendor_name").computed().desc("Vendor name."),
		field(kindString, "device_name").computed().desc("Device model name."),
		field(kindInt, "iommu_group").computed().desc("Host IOMMU group ID."),
		field(kindString, "driver").computed().desc("Bound kernel driver."),
		field(kindBool, "vfio_bound").computed().desc("Whether bound to `vfio-pci`."),
		field(kindBool, "present").computed().desc("Whether present on latest heartbeat."),
		field(kindBool, "in_use").computed().desc("Whether currently attached to a VM."),
		field(kindString, "attached_vm_id").computed().desc("Attached VM UUID, if any."),
		field(kindString, "last_seen_at").computed().desc("Last heartbeat timestamp."),
	})

	readFn := func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		zoneID := toString(d.Get("zone_id"))
		hostID := toString(d.Get("host_id"))
		deviceID := d.Id()
		if deviceID == "" {
			deviceID = toString(d.Get("device_id"))
		}
		path := fmt.Sprintf("/api/v1/zones/%s/hosts/%s/pci-devices", zoneID, hostID)
		dev, err := findPCIDeviceInList(ctx, client, path, deviceID)
		if isNotFound(err) {
			d.SetId("")
			return nil
		}
		if err != nil {
			return diag.FromErr(err)
		}
		if dev == nil {
			d.SetId("")
			return nil
		}
		d.SetId(toString(dev["id"]))
		if err := d.Set("device_id", toString(dev["id"])); err != nil {
			return diag.FromErr(err)
		}
		for _, key := range []string{"host_id", "zone_id", "pci_address", "vendor_id", "pci_class", "device_type", "vendor_name", "device_name", "driver", "attached_vm_id", "last_seen_at"} {
			if err := d.Set(key, toString(dev[key])); err != nil {
				return diag.FromErr(err)
			}
		}
		if v, ok := dev["iommu_group"].(float64); ok {
			if err := d.Set("iommu_group", int(v)); err != nil {
				return diag.FromErr(err)
			}
		}
		for _, key := range []string{"vfio_bound", "passthrough_enabled", "present", "in_use"} {
			if b, ok := dev[key].(bool); ok {
				if err := d.Set(key, b); err != nil {
					return diag.FromErr(err)
				}
			}
		}
		return nil
	}

	patchFn := func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		client := meta.(*Client)
		zoneID := toString(d.Get("zone_id"))
		hostID := toString(d.Get("host_id"))
		deviceID := toString(d.Get("device_id"))
		enabled := d.Get("passthrough_enabled").(bool)
		path := fmt.Sprintf("/api/v1/zones/%s/hosts/%s/pci-devices/%s", zoneID, hostID, deviceID)
		if _, err := client.Patch(ctx, path, map[string]any{"passthrough_enabled": enabled}); err != nil {
			return diag.FromErr(err)
		}
		d.SetId(deviceID)
		return readFn(ctx, d, meta)
	}

	return &schema.Resource{
		Description:   "Manages whether a discovered host PCI/GPU device is enabled for VFIO passthrough to KVM VMs. Destroying this resource disables passthrough (`passthrough_enabled = false`).",
		Schema:        s,
		CreateContext: patchFn,
		ReadContext:   readFn,
		UpdateContext: patchFn,
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			path := fmt.Sprintf("/api/v1/zones/%s/hosts/%s/pci-devices/%s", toString(d.Get("zone_id")), toString(d.Get("host_id")), d.Id())
			if _, err := client.Patch(ctx, path, map[string]any{"passthrough_enabled": false}); err != nil && !isNotFound(err) {
				return diag.FromErr(err)
			}
			d.SetId("")
			return nil
		},
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
				parts := strings.Split(d.Id(), "/")
				if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
					return nil, fmt.Errorf("expected import ID format <zone_id>/<host_id>/<device_id>, got %q", d.Id())
				}
				_ = d.Set("zone_id", parts[0])
				_ = d.Set("host_id", parts[1])
				_ = d.Set("device_id", parts[2])
				d.SetId(parts[2])
				return []*schema.ResourceData{d}, nil
			},
		},
	}
}

func resourceVMPCIDevice() *schema.Resource {
	attrs := append([]attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the VM."),
		field(kindString, "vm_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Stopped KVM (libvirt) VM UUID."),
		field(kindString, "pci_device_id").required().forceNew().validateWith(validateUUIDString).desc("Passthrough-enabled host PCI device UUID on the same host as the VM."),
	}, computedAttrs(pciDeviceAttrs()[1:])...)

	return newResource(resourceConfig{
		description:   "Attaches a passthrough-enabled host PCI/GPU device to a stopped KVM (libvirt) LatticeVE VM.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vms/{vm_id}/pci-devices"),
		createWrapper: "pci_device",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vms/{vm_id}/pci-devices"),
		readWrapper:   "pci_devices",
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/vms/{vm_id}/pci-devices/{id}", d))
			if isNotFound(err) {
				return nil
			}
			return err
		},
		importFields: []string{"project_id", "vm_id"},
	})
}

func dataSourceHostPCIDevices() *schema.Resource {
	itemsSchema := &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem:     &schema.Resource{Schema: buildSchema(computedAttrs(pciDeviceAttrs()))},
	}
	s := buildSchema([]attrSpec{
		field(kindString, "zone_id").required().validateWith(validateUUIDString).desc("Zone UUID containing the host."),
		field(kindString, "host_id").required().validateWith(validateUUIDString).desc("Host UUID to inspect."),
		field(kindString, "device_type").optional().validateWith(validation.StringInSlice([]string{"gpu", "audio", "nic", "storage", "usb", "accelerator", "other"}, false)).desc("Optional device type filter."),
		field(kindBool, "passthrough_enabled").optional().desc("Optional filter by passthrough_enabled state."),
	})
	s["items"] = itemsSchema

	return &schema.Resource{
		Description: "Lists discovered PCI/GPU devices on a LatticeVE compute host.",
		Schema:      s,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			zoneID := toString(d.Get("zone_id"))
			hostID := toString(d.Get("host_id"))
			data, err := client.Get(ctx, fmt.Sprintf("/api/v1/zones/%s/hosts/%s/pci-devices", zoneID, hostID), nil)
			if err != nil {
				return diag.FromErr(err)
			}
			rawItems, err := listItems(data, "pci_devices")
			if err != nil {
				return diag.FromErr(err)
			}
			filterType := toString(d.Get("device_type"))
			rawFilterEnabled, hasEnabled := d.GetOkExists("passthrough_enabled")
			filterEnabled, _ := rawFilterEnabled.(bool)

			filtered := make([]map[string]any, 0, len(rawItems))
			for _, item := range rawItems {
				if filterType != "" && toString(item["device_type"]) != filterType {
					continue
				}
				if hasEnabled {
					b, _ := item["passthrough_enabled"].(bool)
					if b != filterEnabled {
						continue
					}
				}
				filtered = append(filtered, item)
			}
			coerced, err := coerceValue(filtered, itemsSchema)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("items", coerced); err != nil {
				return diag.FromErr(err)
			}
			d.SetId(zoneID + "/" + hostID)
			return nil
		},
	}
}

func dataSourcePCIDevices() *schema.Resource {
	itemsSchema := &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem:     &schema.Resource{Schema: buildSchema(computedAttrs(pciDeviceAttrs()))},
	}
	s := buildSchema([]attrSpec{
		field(kindString, "project_id").required().validateWith(validateUUIDString).desc("Project UUID."),
		field(kindString, "zone_id").optional().validateWith(validateUUIDString).desc("Optional zone UUID filter."),
		field(kindString, "host_id").optional().validateWith(validateUUIDString).desc("Optional host UUID filter."),
		field(kindString, "device_type").optional().validateWith(validation.StringInSlice([]string{"gpu", "audio", "nic", "storage", "usb", "accelerator", "other"}, false)).desc("Optional device type filter."),
		field(kindBool, "available_only").optional().desc("When true, returns only unattached devices."),
	})
	s["items"] = itemsSchema

	return &schema.Resource{
		Description: "Lists passthrough-enabled PCI/GPU devices visible to a LatticeVE project.",
		Schema:      s,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			projectID := toString(d.Get("project_id"))
			q := url.Values{}
			if v := toString(d.Get("zone_id")); v != "" {
				q.Set("zone_id", v)
			}
			if v := toString(d.Get("host_id")); v != "" {
				q.Set("host_id", v)
			}
			if v := toString(d.Get("device_type")); v != "" {
				q.Set("device_type", v)
			}
			if d.Get("available_only").(bool) {
				q.Set("available_only", "true")
			}
			data, err := client.Get(ctx, fmt.Sprintf("/api/v1/projects/%s/pci-devices", projectID), q)
			if err != nil {
				return diag.FromErr(err)
			}
			rawItems, err := listItems(data, "pci_devices")
			if err != nil {
				return diag.FromErr(err)
			}
			coerced, err := coerceValue(rawItems, itemsSchema)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("items", coerced); err != nil {
				return diag.FromErr(err)
			}
			d.SetId(projectID)
			return nil
		},
	}
}
