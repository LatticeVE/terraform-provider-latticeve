package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceVM() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the VM."),
		field(kindString, "name").required().forceNew().desc("VM name."),
		field(kindString, "template_id").optional().forceNew().exactlyOneOf("template_id", "iso_id", "source_vm_id", "source_snapshot_id").desc("Boot template UUID. Mutually exclusive with iso_id, source_vm_id, and source_snapshot_id."),
		field(kindString, "iso_id").optional().forceNew().exactlyOneOf("template_id", "iso_id", "source_vm_id", "source_snapshot_id").inputOnly().desc("Boot ISO UUID stored in Secondary Storage for KVM OS installation. Mutually exclusive with template_id, source_vm_id, and source_snapshot_id."),
		field(kindString, "source_vm_id").optional().forceNew().exactlyOneOf("template_id", "iso_id", "source_vm_id", "source_snapshot_id").inputOnly().validateWith(validateUUIDString).desc("Source VM UUID to clone directly from (stopped VMs or running KVM VMs). Mutually exclusive with template_id, iso_id, and source_snapshot_id."),
		field(kindString, "source_snapshot_id").optional().forceNew().exactlyOneOf("template_id", "iso_id", "source_vm_id", "source_snapshot_id").inputOnly().validateWith(validateUUIDString).desc("Ready VM snapshot UUID to clone into this VM. Mutually exclusive with template_id, iso_id, and source_vm_id."),
		field(kindBool, "include_volumes").optional().forceNew().inputOnly().skipCreate().notSent().desc("When cloning from source_vm_id, also clone attached data volumes. Not supported with source_snapshot_id."),
		field(kindBool, "quiesce").optional().forceNew().inputOnly().skipCreate().notSent().desc("When cloning a running KVM VM from source_vm_id, freeze guest filesystems before copying disks. Not supported with source_snapshot_id."),
		field(kindString, "mounted_iso_id").computed().jsonName("iso_id").desc("Currently mounted CD-ROM ISO UUID, if any. This reflects runtime attachment/detachment and does not trigger replacement."),
		field(kindString, "offering_id").optional().computed().desc("Instance type UUID. Required when launching from template_id or iso_id; optional when cloning from source_vm_id or source_snapshot_id. Updating this value resizes a stopped non-K3s VM in place while preserving root_disk_bytes."),
		field(kindString, "firmware").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"bios", "uefi", "uefi_secure"}, false)).desc("Optional KVM guest firmware mode: bios, uefi, or uefi_secure (defaults to template/ISO setting)."),
		field(kindBool, "tpm_enabled").optional().computed().forceNew().desc("Optional emulated vTPM 2.0 device for KVM VMs (defaults to template/ISO setting; requires swtpm on host)."),
		field(kindListString, "additional_network_ids").optional().forceNew().inputOnly().desc("Optional additional project network UUIDs in the same zone for multi-NIC VMs (eth1..eth7; up to 7 additional networks). Requires network_id."),
		field(kindSetString, "pci_device_ids").optional().forceNew().inputOnly().desc("Optional passthrough-enabled host PCI/GPU device UUIDs on the same host (KVM VMs only, up to 8 devices)."),
		field(kindInt, "root_disk_bytes").optional().computed().forceNew().validateWith(validateRootDiskBytes).desc("Optional custom root disk size in bytes (512-byte aligned). Defaults to the instance type's root_disk_bytes."),
		field(kindListObject, "data_disk").jsonName("data_disks").optional().forceNew().max(8).inputOnly().elem(
			field(kindString, "name").optional().forceNew().validateWith(validateText(128, false)).desc("Optional volume name (defaults to <vm-name>-disk-<index>)."),
			field(kindInt, "size_bytes").required().forceNew().validateWith(validateVolumeSize).desc("Data disk size in bytes (minimum 1 GiB, 512-byte aligned)."),
			field(kindString, "format").optional().forceNew().defaultVal("raw").validateWith(validation.StringInSlice([]string{"raw", "qcow2"}, false)).desc("Disk format: raw or qcow2 (Firecracker requires raw)."),
			field(kindString, "storage_pool_id").optional().forceNew().validateWith(validateUUIDString).desc("Optional storage pool UUID (defaults to the VM storage pool)."),
		).desc("Optional additional data disks provisioned as attached project volumes (vdb-vdi) on initial launch."),
		field(kindString, "network_id").optional().forceNew().desc("Project network UUID."),
		field(kindString, "storage_pool_id").optional().computed().forceNew().desc("Storage pool UUID. Omit for automatic placement."),
		field(kindString, "cloud_init_user_data").optional().forceNew().sensitive().desc("Cloud-init user data. Sensitive and stored in Terraform state because it is ForceNew."),
		field(kindSetString, "ssh_key_ids").optional().forceNew().desc("Project SSH key UUIDs injected into the VM."),
		field(kindString, "job_id").computed().desc("Create job UUID."),
		field(kindString, "runtime").computed().desc("VM runtime: libvirt or firecracker."),
		field(kindString, "state").computed().desc("VM state."),
		field(kindInt, "cpus").computed().desc("vCPU count."),
		field(kindInt, "memory_bytes").computed().desc("Memory in bytes."),
		field(kindString, "host_id").computed().desc("Host running the VM."),
		field(kindString, "preferred_storage_pool_id").computed().desc("Preferred storage pool UUID."),
		field(kindString, "root_disk_id").computed().desc("Root disk UUID."),
		field(kindFloat, "cpu_percent").computed().desc("Latest CPU utilization."),
		field(kindInt, "memory_used_bytes").computed().desc("Latest memory usage in bytes."),
		field(kindListString, "ip_addresses").computed().desc("VM IP addresses."),
		field(kindListString, "floating_ips").computed().desc("Associated floating IPs."),
		field(kindString, "k3s_cluster_id").computed().desc("Owning K3s cluster UUID if this VM is a managed K3s node."),
		field(kindString, "k3s_cluster_name").computed().desc("Owning K3s cluster name if this VM is a managed K3s node."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	res := newResource(resourceConfig{
		description:  "Manages a LatticeVE virtual machine. Provision from a ready template (`template_id`), a bootable ISO in Secondary Storage (`iso_id`), a direct VM clone (`source_vm_id`), or a ready VM snapshot (`source_snapshot_id`). Clone requests copy the source VM's launch configuration; launch-only attributes (`root_disk_bytes`, `data_disk`, `storage_pool_id`, `cloud_init_user_data`, `additional_network_ids`, `pci_device_ids`, `firmware`, `tpm_enabled`) cannot be set with `source_vm_id` or `source_snapshot_id`.",
		attrs:        attrs,
		createExtras: map[string]string{"job_id": "job_id"},
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			sourceVMID := strings.TrimSpace(toString(d.Get("source_vm_id")))
			sourceSnapID := strings.TrimSpace(toString(d.Get("source_snapshot_id")))
			if sourceVMID != "" || sourceSnapID != "" {
				if err := validateVMCloneOptions(d, sourceSnapID != ""); err != nil {
					return err
				}
				payload := map[string]any{"name": toString(d.Get("name"))}
				if v := strings.TrimSpace(toString(d.Get("offering_id"))); v != "" {
					payload["offering_id"] = v
				}
				if v := strings.TrimSpace(toString(d.Get("network_id"))); v != "" {
					payload["network_id"] = v
				}
				if rawSet, ok := d.Get("ssh_key_ids").(*schema.Set); ok && rawSet.Len() > 0 {
					keys := make([]string, 0, rawSet.Len())
					for _, item := range rawSet.List() {
						keys = append(keys, toString(item))
					}
					payload["ssh_key_ids"] = keys
				}
				var path string
				if sourceVMID != "" {
					payload["include_volumes"] = d.Get("include_volumes").(bool)
					payload["quiesce"] = d.Get("quiesce").(bool)
					path = resolvePath("/api/v1/projects/{project_id}/vms/", d) + sourceVMID + "/clone"
				} else {
					path = resolvePath("/api/v1/projects/{project_id}/vm-snapshots/", d) + sourceSnapID + "/clone"
				}
				data, err := client.Post(ctx, path, payload, nil)
				if err != nil {
					return err
				}
				vm, err := unwrapObject(data, "vm")
				if err != nil {
					return err
				}
				id, err := requireResourceID(vm, "vm")
				if err != nil {
					return err
				}
				d.SetId(id)
				if err := setAttrs(d, attrs, vm); err != nil {
					return err
				}
				_ = d.Set("template_id", "")
				if s := toString(vm["state"]); s == "provisioning" || s == "queued" {
					settled, err := waitForListedState(ctx, client, resolvePath("/api/v1/projects/{project_id}/vms", d), "vms", id, func(obj map[string]any) (bool, error) {
						switch toString(obj["state"]) {
						case "provisioning", "queued":
							return false, nil
						case "error":
							return false, fmt.Errorf("cloned VM %s failed to provision", id)
						default:
							return true, nil
						}
					})
					if err != nil {
						return err
					}
					if err := setAttrs(d, attrs, settled); err != nil {
						return err
					}
					_ = d.Set("template_id", "")
				}
				return nil
			}
			if strings.TrimSpace(toString(d.Get("offering_id"))) == "" {
				return fmt.Errorf("offering_id is required when launching a VM from template_id or iso_id")
			}
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			key, err := newIdempotencyKey()
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/vms", d), payload, map[string]string{"Idempotency-Key": key})
			if err != nil {
				return err
			}
			vm, err := unwrapObject(data, "vm")
			if err != nil {
				return err
			}
			id, err := requireResourceID(vm, "vm")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, vm); err != nil {
				return err
			}
			jobID := toString(data["job_id"])
			if jobID != "" {
				if err := d.Set("job_id", jobID); err != nil {
					return err
				}
			}
			if s := toString(vm["state"]); s == "queued" || s == "provisioning" {
				settled, err := waitForListedState(ctx, client, resolvePath("/api/v1/projects/{project_id}/vms", d), "vms", id, func(obj map[string]any) (bool, error) {
					switch toString(obj["state"]) {
					case "queued", "provisioning":
						return false, nil
					case "error":
						return false, fmt.Errorf("VM %s failed to provision: %s", id, deletionErrorDetail(obj))
					default:
						return true, nil
					}
				})
				if err != nil {
					return err
				}
				if err := setAttrs(d, attrs, settled); err != nil {
					return err
				}
				if jobID != "" {
					if err := d.Set("job_id", jobID); err != nil {
						return err
					}
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/vms"),
		readWrapper: "vms",
		afterRead: func(ctx context.Context, d *schema.ResourceData, client *Client, obj map[string]any) error {
			if toString(d.Get("source_vm_id")) != "" || toString(d.Get("source_snapshot_id")) != "" {
				if err := d.Set("template_id", ""); err != nil {
					return err
				}
			}
			return nil
		},
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if !d.HasChange("offering_id") {
				return nil
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/vms/{id}/resize", d), map[string]any{
				"offering_id": toString(d.Get("offering_id")),
			}, nil)
			if err != nil {
				return err
			}
			vm, err := unwrapObject(data, "vm")
			if err != nil {
				return err
			}
			return setAttrs(d, attrs, vm)
		},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			key, err := newIdempotencyKey()
			if err != nil {
				return err
			}
			_, err = client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/vms/{id}/actions", d), map[string]any{"action": "delete"}, map[string]string{"Idempotency-Key": key})
			if err != nil {
				if isNotFound(err) {
					return nil
				}
				return err
			}
			return waitForListedDeletion(ctx, client, resolvePath("/api/v1/projects/{project_id}/vms", d), "vms", d.Id())
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
	})
	res.CustomizeDiff = func(ctx context.Context, d *schema.ResourceDiff, meta any) error {
		if d.Id() != "" {
			return nil
		}
		sourceVMID := strings.TrimSpace(toString(d.Get("source_vm_id")))
		sourceSnapID := strings.TrimSpace(toString(d.Get("source_snapshot_id")))
		sourceVMUnknown := !d.NewValueKnown("source_vm_id")
		sourceSnapUnknown := !d.NewValueKnown("source_snapshot_id")
		if sourceVMID == "" && sourceSnapID == "" && !sourceVMUnknown && !sourceSnapUnknown {
			return nil
		}
		return validateVMCloneOptions(d, sourceSnapID != "" || sourceSnapUnknown)
	}
	return res
}

// validateVMCloneOptions ensures clone requests only use fields supported by
// the controller's VM clone payloads. Launch-only attributes cannot be forwarded
// through the clone endpoints and would otherwise be silently dropped.
func validateVMCloneOptions(d rawConfigGetter, fromSnapshot bool) error {
	for _, name := range []string{
		"root_disk_bytes", "data_disk", "storage_pool_id", "cloud_init_user_data",
		"additional_network_ids", "pci_device_ids", "firmware", "tpm_enabled",
	} {
		if attrExplicitlyConfigured(d, name) {
			return fmt.Errorf("%s is not supported when cloning from source_vm_id or source_snapshot_id; configure it on the source VM instead", name)
		}
	}
	if fromSnapshot {
		if value, ok := d.Get("include_volumes").(bool); ok && value {
			return fmt.Errorf("include_volumes is not supported when cloning from source_snapshot_id; snapshot clones always include attached data disks")
		}
		if value, ok := d.Get("quiesce").(bool); ok && value {
			return fmt.Errorf("quiesce is not supported when cloning from source_snapshot_id")
		}
	}
	return nil
}

func resourceNetwork() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the network."),
		field(kindString, "zone_id").required().forceNew().desc("Zone UUID."),
		field(kindString, "offering_id").optional().computed().forceNew().deprecated("Configure topology, dhcp4_enabled, dhcp6_enabled, and ra_enabled directly on latticeve_network instead.").desc("Optional legacy network profile UUID. Omit to configure topology and DHCP/RA directly on the network."),
		field(kindString, "topology").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"routed", "l2"}, false)).desc("Network topology: routed (requires vpc_id) or l2 (direct provider bridge or isolated switch). Defaults to routed when vpc_id is set, or l2 otherwise."),
		field(kindBool, "ipv4_enabled").computed().desc("Whether IPv4 addressing is configured on this network."),
		field(kindBool, "ipv6_enabled").computed().desc("Whether IPv6 addressing is configured on this network."),
		field(kindBool, "dhcp4_enabled").optional().computed().forceNew().desc("Enable OVN DHCPv4. Defaults to true for VPC subnets and isolated L2 networks with ipv4_cidr, and false for provider-bound L2 bridges (so an external router/DHCP server serves IPs)."),
		field(kindBool, "dhcp6_enabled").optional().computed().forceNew().desc("Enable OVN DHCPv6. Defaults to true for VPC subnets and isolated L2 networks with ipv6_prefix, and false for provider-bound L2 bridges."),
		field(kindBool, "ra_enabled").optional().computed().forceNew().desc("Enable IPv6 Router Advertisements. Defaults to true for routed networks with ipv6_prefix, and false otherwise."),
		field(kindString, "vpc_id").optional().forceNew().conflictsWith("provider_network_id").desc("Parent VPC UUID. Required for routed networks; forbidden for L2 networks."),
		field(kindString, "name").required().forceNew().desc("Network name."),
		field(kindString, "ipv4_cidr").optional().forceNew().validateWith(validateIPv4CIDR).desc("IPv4 CIDR."),
		field(kindString, "ipv4_gateway").optional().forceNew().validateWith(validateIPv4Address).desc("IPv4 gateway."),
		field(kindString, "ipv6_prefix").optional().forceNew().validateWith(validateIPv6Prefix64).desc("IPv6 /64 prefix."),
		field(kindString, "ipv6_gateway").optional().forceNew().validateWith(validateIPv6Address).desc("IPv6 gateway."),
		field(kindString, "provider_network_id").optional().forceNew().conflictsWith("vpc_id").desc("Provider network UUID for direct L2 bridge networks (l2 topology only)."),
		field(kindString, "snat_ip").computed().desc("SNAT IP (legacy standalone routed networks only; VPC SNAT IPs are exposed on latticeve_vpc)."),
		field(kindString, "state").computed().desc("Network state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE project network. Configure `topology` (`routed` or `l2`) and DHCP/RA options directly on the network without a separate network profile. Routed networks must belong to a VPC (`vpc_id` is required); L2 networks (provider-bound or isolated) remain standalone without a VPC.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/networks"),
		createWrapper: "network",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/networks"),
		readWrapper:   "networks",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/networks/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
	})
}

func resourceVPC() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the VPC."),
		field(kindString, "zone_id").required().forceNew().desc("Zone UUID."),
		field(kindString, "name").required().desc("VPC name."),
		field(kindString, "cidr").required().forceNew().validateWith(validateIPv4CIDR).desc("VPC IPv4 CIDR."),
		field(kindString, "external_provider_network_id").optional().forceNew().desc("External provider network UUID for SNAT."),
		field(kindString, "snat_ip").computed().desc("SNAT IP."),
		field(kindString, "state").computed().desc("VPC state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE VPC.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vpcs"),
		createWrapper: "vpc",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vpcs/{id}"),
		readWrapper:   "vpc",
		readSingle:    true,
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/vpcs/{id}"),
		updateMethod:  "PATCH",
		updateWrapper: "vpc",
		updateFields:  []string{"name"},
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/vpcs/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
	})
}

func resourceVPCRoute() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the VPC."),
		field(kindString, "vpc_id").required().forceNew().skipCreate().desc("VPC UUID."),
		field(kindString, "destination_cidr").required().forceNew().validateWith(validateIPv4CIDR).desc("Destination IPv4 CIDR."),
		field(kindString, "next_hop").required().forceNew().validateWith(validateIPv4Address).desc("Next-hop IPv4 address."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a static route on a LatticeVE VPC.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vpcs/{vpc_id}/routes"),
		createWrapper: "route",
		readCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) (bool, error) {
			data, err := client.Get(ctx, resolvePath("/api/v1/projects/{project_id}/vpcs/{vpc_id}", d), nil)
			if err != nil {
				if isNotFound(err) {
					return false, nil
				}
				return false, err
			}
			routes, err := listItems(data, "routes")
			if err != nil {
				return false, err
			}
			route := findByID(routes, d.Id())
			if route == nil {
				return false, nil
			}
			return true, setAttrs(d, attrs, route)
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/vpcs/{vpc_id}/routes/{id}"),
		importFields: []string{"project_id", "vpc_id"},
	})
}

func resourceVPCPeering() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the peering."),
		field(kindString, "zone_id").required().forceNew().desc("Zone UUID."),
		field(kindString, "name").required().forceNew().desc("Peering name."),
		field(kindString, "vpc_a_id").required().forceNew().desc("First VPC UUID."),
		field(kindString, "vpc_b_id").required().forceNew().desc("Second VPC UUID."),
		field(kindString, "transit_cidr").computed().desc("Transit CIDR."),
		field(kindString, "state").computed().desc("Peering state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a peering between two LatticeVE VPCs.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vpc-peerings"),
		createWrapper: "vpc_peering",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vpc-peerings"),
		readWrapper:   "vpc_peerings",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/vpc-peerings/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
	})
}

func resourceK3sCluster() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the cluster."),
		field(kindString, "name").required().forceNew().desc("Cluster name."),
		field(kindString, "network_id").required().forceNew().desc("Project network UUID."),
		field(kindString, "storage_pool_id").optional().forceNew().desc("Storage pool UUID."),
		field(kindString, "runtime").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"libvirt", "firecracker"}, false)).desc("Runtime: libvirt or firecracker. Defaults from the template format."),
		field(kindString, "architecture").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"amd64", "arm64"}, false)).desc("CPU architecture: amd64 or arm64. Inferred from template_id when provided."),
		field(kindString, "cni").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"cilium", "flannel"}, false)).desc("CNI: cilium or flannel."),
		field(kindString, "k3s_version").required().desc("k3s version, for example v1.32.3+k3s1."),
		field(kindString, "template_id").optional().computed().desc("Optional node template UUID. For Firecracker clusters, omit to auto-resolve the ready official image matching k3s_version; update in-place alongside k3s_version during rolling upgrades."),
		field(kindString, "control_plane_offering_id").required().forceNew().desc("Control-plane instance type UUID."),
		field(kindString, "worker_offering_id").required().forceNew().desc("Worker instance type UUID."),
		field(kindInt, "control_plane_count").optional().computed().validateWith(validation.IntInSlice([]int{1, 3, 5})).desc("Control-plane count: 1, 3, or 5."),
		field(kindInt, "worker_count").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Worker count."),
		field(kindBool, "autoscale_enabled").optional().computed().desc("Enable worker autoscaling."),
		field(kindInt, "min_workers").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Minimum workers."),
		field(kindInt, "max_workers").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Maximum workers."),
		field(kindInt, "scale_up_cpu_percent").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Scale-up CPU threshold."),
		field(kindInt, "scale_down_cpu_percent").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Scale-down CPU threshold."),
		field(kindInt, "cooldown_seconds").optional().computed().validateWith(validation.IntAtLeast(0)).desc("Autoscale cooldown in seconds."),
		field(kindBool, "auto_upgrade_enabled").optional().computed().desc("Enable automatic k3s patch upgrades."),
		field(kindString, "upgrade_channel").optional().computed().validateWith(validation.StringInSlice([]string{"stable", "latest", "patch"}, false)).desc("Automatic upgrade channel: stable, latest, or patch."),
		field(kindBool, "auto_heal_enabled").optional().computed().desc("Enable opt-in automatic replacement of unhealthy nodes (agent-first, 15-minute cooldown; never auto-replaces a sole control-plane server)."),
		field(kindSetString, "ssh_authorized_keys").optional().forceNew().desc("Raw SSH public keys injected into libvirt nodes. Not supported for Firecracker."),
		field(kindSetString, "ssh_key_ids").optional().forceNew().desc("Project SSH key UUIDs injected into libvirt nodes. Not supported for Firecracker."),
		field(kindString, "join_token").computed().sensitive().desc("Initial cluster join token."),
		field(kindString, "last_scaled_at").computed().desc("Last autoscale timestamp."),
		field(kindString, "last_scale_reason").computed().desc("Last autoscale reason."),
		field(kindString, "last_upgraded_at").computed().desc("Last automatic upgrade timestamp."),
		field(kindString, "last_healed_at").computed().desc("Timestamp of the most recent automatic node healing event."),
		field(kindString, "api_endpoint").computed().desc("Kubernetes API endpoint."),
		field(kindBool, "kubeconfig_ready").computed().desc("Whether kubeconfig is available."),
		field(kindString, "state").computed().desc("Cluster state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "last_error").computed().desc("Last reconciliation error."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
		field(kindListObject, "nodes").computed().elem(
			field(kindString, "id").computed(),
			field(kindString, "cluster_id").computed(),
			field(kindString, "project_id").computed(),
			field(kindString, "role").computed(),
			field(kindInt, "ordinal").computed(),
			field(kindString, "vm_id").computed(),
			field(kindString, "port_id").computed(),
			field(kindString, "vm_state").computed(),
			field(kindString, "node_name").computed(),
			field(kindString, "node_ip").computed(),
			field(kindString, "k3s_version").computed(),
			field(kindString, "state").computed(),
			field(kindString, "replace_requested_at").computed(),
			field(kindString, "replace_reason").computed(),
			field(kindString, "created_at").computed(),
			field(kindString, "updated_at").computed(),
		).desc("Cluster nodes."),
	}
	res := newResource(resourceConfig{
		description:   "Manages a LatticeVE managed k3s cluster.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/k3s-clusters"),
		createWrapper: "cluster",
		createExtras:  map[string]string{"join_token": "join_token"},
		readCustom:    k3sRead(attrs),
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/k3s-clusters/{id}/scale"),
		updateMethod:  "POST",
		updateWrapper: "cluster",
		updateFields:  []string{"control_plane_count", "worker_count", "k3s_version", "template_id", "autoscale_enabled", "min_workers", "max_workers", "scale_up_cpu_percent", "scale_down_cpu_percent", "cooldown_seconds", "auto_upgrade_enabled", "upgrade_channel", "auto_heal_enabled"},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/k3s-clusters/{id}", d)); err != nil {
				if isNotFound(err) {
					return nil
				}
				return err
			}
			return waitForSingleDeletion(ctx, client, resolvePath("/api/v1/projects/{project_id}/k3s-clusters/{id}", d), "cluster", d.Id())
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(45 * time.Minute),
			Update: schema.DefaultTimeout(45 * time.Minute),
			Delete: schema.DefaultTimeout(30 * time.Minute),
		},
	})
	res.CustomizeDiff = func(ctx context.Context, d *schema.ResourceDiff, meta any) error {
		if toString(d.Get("runtime")) == "firecracker" {
			if keys := toSlice(d.Get("ssh_authorized_keys")); len(keys) > 0 {
				return fmt.Errorf("ssh_authorized_keys is not supported for Firecracker k3s clusters")
			}
			if keys := toSlice(d.Get("ssh_key_ids")); len(keys) > 0 {
				return fmt.Errorf("ssh_key_ids is not supported for Firecracker k3s clusters")
			}
		}
		return nil
	}
	return res
}

func resourceK3sNodePool() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().normalizeLower().validateWith(validateUUIDString).desc("Project UUID."),
		field(kindString, "cluster_id").required().forceNew().skipCreate().normalizeLower().validateWith(validateUUIDString).desc("Owning K3s cluster UUID."),
		field(kindString, "name").required().forceNew().desc("Node pool name (lowercase DNS label, 1-63 chars)."),
		field(kindString, "offering_id").required().forceNew().normalizeLower().validateWith(validateUUIDString).desc("Instance type UUID for pool nodes."),
		field(kindString, "architecture").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"amd64", "arm64"}, false)).desc("Node CPU architecture: amd64 or arm64."),
		field(kindString, "template_id").optional().forceNew().clearIfMissing().normalizeLower().validateWith(validateUUIDString).desc("Optional template UUID override for pool nodes."),
		field(kindString, "storage_pool_id").optional().forceNew().clearIfMissing().normalizeLower().validateWith(validateUUIDString).desc("Optional storage pool UUID override."),
		field(kindInt, "desired_count").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Desired number of worker nodes in this pool."),
		field(kindBool, "autoscale_enabled").optional().computed().desc("Enable autoscaling for this pool."),
		field(kindInt, "min_nodes").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Minimum nodes when autoscaling."),
		field(kindInt, "max_nodes").optional().computed().validateWith(validation.IntBetween(0, 100)).desc("Maximum nodes when autoscaling."),
		field(kindMapString, "labels").optional().clearIfMissing().desc("Kubernetes node labels applied to pool nodes."),
		field(kindSetObject, "taints").optional().clearIfMissing().elem(
			field(kindString, "key").required().desc("Taint key."),
			field(kindString, "value").optional().desc("Optional taint value."),
			field(kindString, "effect").required().validateWith(validation.StringInSlice([]string{"NoSchedule", "PreferNoSchedule", "NoExecute"}, false)).desc("Taint effect."),
		).desc("Kubernetes node taints applied to pool nodes."),
		field(kindInt, "ready_count").computed().desc("Number of ready nodes in this pool."),
		field(kindString, "state").computed().desc("Node pool state."),
		field(kindString, "last_scaled_at").computed().desc("Timestamp of the last autoscaling action."),
		field(kindString, "last_scale_reason").computed().desc("Reason for the last autoscaling action."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a dedicated worker node pool in a LatticeVE K3s cluster.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/k3s-clusters/{cluster_id}/node-pools"),
		createWrapper: "node_pool",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/k3s-clusters/{cluster_id}/node-pools/{id}"),
		readWrapper:   "node_pool",
		readSingle:    true,
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/k3s-clusters/{cluster_id}/node-pools/{id}"),
		updateMethod:  "PATCH",
		updateWrapper: "node_pool",
		updateFields:  []string{"desired_count", "autoscale_enabled", "min_nodes", "max_nodes", "labels", "taints"},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			path := resolvePath("/api/v1/projects/{project_id}/k3s-clusters/{cluster_id}/node-pools/{id}", d)
			if err := client.Delete(ctx, path); err != nil {
				if isNotFound(err) {
					return nil
				}
				return err
			}
			return waitForSingleDeletion(ctx, client, path, "node_pool", d.Id())
		},
		importFields: []string{"project_id", "cluster_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(30 * time.Minute),
			Update: schema.DefaultTimeout(30 * time.Minute),
			Delete: schema.DefaultTimeout(20 * time.Minute),
		},
	})
}

func k3sRead(attrs []attrSpec) func(context.Context, *schema.ResourceData, *Client) (bool, error) {
	return func(ctx context.Context, d *schema.ResourceData, client *Client) (bool, error) {
		data, err := client.Get(ctx, resolvePath("/api/v1/projects/{project_id}/k3s-clusters/{id}", d), nil)
		if err != nil {
			if isNotFound(err) {
				return false, nil
			}
			return false, err
		}
		cluster, err := unwrapObject(data, "cluster")
		if err != nil {
			return false, err
		}
		if err := setAttrs(d, attrs, cluster); err != nil {
			return false, err
		}
		if nodes, ok := data["nodes"]; ok {
			if err := setOneAttr(d, attrs, "nodes", nodes); err != nil {
				return false, err
			}
		}
		return true, nil
	}
}

func resourceInstanceGroup() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the instance group."),
		field(kindString, "name").required().forceNew().desc("Group name."),
		field(kindString, "description").optional().forceNew().desc("Group description."),
		field(kindSetString, "vm_ids").optional().computed().skipCreate().desc("VM UUIDs in the group."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Manages a LatticeVE instance group and its VM membership.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desired := toSlice(d.Get("vm_ids"))
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/instance-groups", d), payload, nil)
			if err != nil {
				return err
			}
			group, err := unwrapObject(data, "instance_group")
			if err != nil {
				return err
			}
			id, err := requireResourceID(group, "instance group")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, group); err != nil {
				return err
			}
			for _, raw := range desired {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/instance-groups/{id}/vms", d), map[string]any{"vm_id": toString(raw)}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/instance-groups"),
		readWrapper: "instance_groups",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			oldRaw, newRaw := d.GetChange("vm_ids")
			oldSet, newSet := toStringSet(oldRaw), toStringSet(newRaw)
			for _, raw := range newSet.Difference(oldSet).List() {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/instance-groups/{id}/vms", d), map[string]any{"vm_id": toString(raw)}, nil); err != nil {
					return err
				}
			}
			for _, raw := range oldSet.Difference(newSet).List() {
				vmID := toString(raw)
				if !validUUID(vmID) {
					return fmt.Errorf("instance group contains an invalid VM ID")
				}
				path := resolvePath("/api/v1/projects/{project_id}/instance-groups/{id}/vms", d) + "/" + escapePathSegment(vmID)
				if err := client.Delete(ctx, path); err != nil && !isNotFound(err) {
					return err
				}
			}
			return nil
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/instance-groups/{id}"),
		importFields: []string{"project_id"},
	})
}

func resourceAffinityGroup() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the affinity group."),
		field(kindString, "name").required().forceNew().desc("Group name."),
		field(kindString, "type").required().forceNew().validateWith(validation.StringInSlice([]string{"host_affinity", "host_anti_affinity"}, false)).desc("Affinity type: host_affinity or host_anti_affinity."),
		field(kindString, "description").optional().forceNew().desc("Group description."),
		field(kindSetString, "vm_ids").optional().computed().skipCreate().desc("VM UUIDs in the group."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Manages a LatticeVE affinity or anti-affinity group and its VM membership.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desired := toSlice(d.Get("vm_ids"))
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/affinity-groups", d), payload, nil)
			if err != nil {
				return err
			}
			group, err := unwrapObject(data, "affinity_group")
			if err != nil {
				return err
			}
			id, err := requireResourceID(group, "affinity group")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, group); err != nil {
				return err
			}
			for _, raw := range desired {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/affinity-groups/{id}/vms", d), map[string]any{"vm_id": toString(raw)}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/affinity-groups"),
		readWrapper: "affinity_groups",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			oldRaw, newRaw := d.GetChange("vm_ids")
			oldSet, newSet := toStringSet(oldRaw), toStringSet(newRaw)
			for _, raw := range newSet.Difference(oldSet).List() {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/affinity-groups/{id}/vms", d), map[string]any{"vm_id": toString(raw)}, nil); err != nil {
					return err
				}
			}
			for _, raw := range oldSet.Difference(newSet).List() {
				vmID := toString(raw)
				if !validUUID(vmID) {
					return fmt.Errorf("affinity group contains an invalid VM ID")
				}
				path := resolvePath("/api/v1/projects/{project_id}/affinity-groups/{id}/vms", d) + "/" + escapePathSegment(vmID)
				if err := client.Delete(ctx, path); err != nil && !isNotFound(err) {
					return err
				}
			}
			return nil
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/affinity-groups/{id}"),
		importFields: []string{"project_id"},
	})
}

func resourceAutoScaleGroup() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the autoscale group."),
		field(kindString, "name").required().forceNew().desc("Group name."),
		field(kindString, "template_id").required().forceNew().desc("VM template UUID."),
		field(kindString, "offering_id").required().forceNew().desc("Instance type UUID."),
		field(kindString, "network_id").optional().forceNew().desc("Project network UUID."),
		field(kindString, "storage_pool_id").optional().forceNew().desc("Storage pool UUID."),
		field(kindInt, "min_members").optional().computed().validateWith(validation.IntAtLeast(0)).desc("Minimum members."),
		field(kindInt, "max_members").optional().computed().validateWith(validation.IntAtLeast(0)).desc("Maximum members."),
		field(kindInt, "desired_members").optional().computed().validateWith(validation.IntAtLeast(0)).desc("Desired members."),
		field(kindInt, "cooldown_seconds").optional().computed().forceNew().validateWith(validation.IntAtLeast(0)).desc("Autoscale cooldown in seconds."),
		field(kindInt, "scale_up_cpu_percent").optional().computed().forceNew().validateWith(validation.IntBetween(0, 100)).desc("Scale-up CPU threshold."),
		field(kindInt, "scale_down_cpu_percent").optional().computed().forceNew().validateWith(validation.IntBetween(0, 100)).desc("Scale-down CPU threshold."),
		field(kindString, "state").optional().computed().skipCreate().validateWith(validation.StringInSlice([]string{"enabled", "disabled"}, false)).desc("Group state: enabled or disabled."),
		field(kindInt, "current_members").computed().desc("Current member count."),
		field(kindSetString, "vm_ids").computed().desc("Managed VM UUIDs."),
		field(kindFloat, "last_avg_cpu_percent").computed().desc("Last average CPU percentage."),
		field(kindString, "last_scaled_at").computed().desc("Last scale timestamp."),
		field(kindString, "last_scale_action").computed().desc("Last scale action."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Manages a LatticeVE autoscale VM group.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desiredState := toString(d.Get("state"))
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/autoscale-groups", d), payload, nil)
			if err != nil {
				return err
			}
			group, err := unwrapObject(data, "autoscale_group")
			if err != nil {
				return err
			}
			id, err := requireResourceID(group, "autoscale_group")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, group); err != nil {
				return err
			}
			if strings.EqualFold(desiredState, "disabled") {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/autoscale-groups/{id}/scale", d), map[string]any{"state": "disabled"}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		readPath:      pathTemplate("/api/v1/projects/{project_id}/autoscale-groups"),
		readWrapper:   "autoscale_groups",
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/autoscale-groups/{id}/scale"),
		updateMethod:  "POST",
		updateFields:  []string{"min_members", "max_members", "desired_members", "state"},
		updateWrapper: "autoscale_group",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/autoscale-groups/{id}"),
		importFields:  []string{"project_id"},
	})
}

func resourceISO() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the ISO."),
		field(kindString, "name").required().forceNew().desc("ISO name."),
		field(kindString, "url").optional().forceNew().exactlyOneOf("url", "source_url", "image_file").validateWith(validateISOURL).desc("Legacy external ISO URL (not cached in Secondary Storage). Omit when using source_url or image_file."),
		field(kindString, "source_url").optional().forceNew().sensitive().exactlyOneOf("url", "source_url", "image_file").validateWith(validateTemplateSourceURL).desc("Public HTTPS URL to download and verify into Secondary Storage."),
		field(kindString, "source_sha256").optional().forceNew().conflictsWith("url", "image_file").validateWith(validateSHA256Hex).desc("Optional expected 64-character hex SHA-256 checksum for source_url."),
		field(kindString, "image_file").optional().forceNew().notSent().inputOnly().exactlyOneOf("url", "source_url", "image_file").conflictsWith("source_sha256").desc("Optional local .iso file inside the provider working directory to stream into Secondary Storage."),
		field(kindString, "os_type").optional().computed().forceNew().desc("Operating system type."),
		field(kindString, "architecture").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"amd64", "arm64"}, false)).desc("CPU architecture: amd64 or arm64."),
		field(kindString, "firmware").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"bios", "uefi", "uefi_secure"}, false)).desc("Default guest firmware mode inherited by VMs installed from this ISO."),
		field(kindBool, "tpm_enabled").optional().computed().forceNew().desc("Enable emulated vTPM 2.0 by default for VMs installed from this ISO."),
		field(kindBool, "bootable").optional().computed().forceNew().desc("Whether the ISO is bootable."),
		field(kindInt, "size_bytes").optional().computed().forceNew().validateWith(validation.IntAtLeast(0)).desc("ISO size in bytes."),
		field(kindString, "raw_sha256").computed().desc("Verified SHA-256 digest of the ISO stored in Secondary Storage."),
		field(kindBool, "stored").computed().desc("Whether the ISO image bytes are stored in Secondary Storage."),
		field(kindBool, "importing").computed().desc("Whether an asynchronous URL import is currently in progress."),
		field(kindString, "import_error").computed().desc("Bounded error message from a failed ISO import."),
		field(kindString, "vm_id").optional().skipCreate().desc("Optional VM UUID to attach this stored ISO to. Legacy URL-only ISOs cannot be attached."),
		field(kindString, "attached_vm_id").computed().desc("VM UUID the ISO is attached to."),
		field(kindString, "state").computed().desc("ISO state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description: "Manages a LatticeVE ISO stored in Secondary Storage (via HTTPS `source_url` or local `image_file`) or referenced by legacy `url`, and its optional instance attachment.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desiredVM := toString(d.Get("vm_id"))
			imageFile := strings.TrimSpace(toString(d.Get("image_file")))
			sourceURL := strings.TrimSpace(toString(d.Get("source_url")))
			legacyURL := strings.TrimSpace(toString(d.Get("url")))
			if imageFile == "" && sourceURL == "" && legacyURL == "" {
				return fmt.Errorf("one of url, source_url, or image_file must be set when creating an ISO")
			}
			if legacyURL != "" && desiredVM != "" {
				return fmt.Errorf("legacy URL-only ISOs cannot be attached; use source_url or image_file")
			}
			var image *os.File
			var imageInfo os.FileInfo
			if imageFile != "" {
				file, info, _, err := openTemplateImageFile(imageFile)
				if err != nil {
					return err
				}
				defer file.Close()
				image, imageInfo = file, info
			}
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			if image != nil {
				payload["upload_pending"] = true
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/isos", d), payload, nil)
			if err != nil {
				return err
			}
			iso, err := unwrapObject(data, "iso")
			if err != nil {
				return err
			}
			id, err := requireResourceID(iso, "ISO")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, iso); err != nil {
				return err
			}
			if image != nil {
				importPath := resolvePath("/api/v1/projects/{project_id}/isos/{id}/import", d)
				result, err := client.Upload(ctx, importPath, image, imageInfo.Size())
				if err != nil {
					return fmt.Errorf("ISO %s was created but image upload failed; the ISO remains in the controller: %w", id, err)
				}
				for _, name := range []string{"size_bytes", "raw_sha256", "stored", "state"} {
					if value, ok := result[name]; ok {
						if err := setOneAttr(d, attrs, name, value); err != nil {
							return fmt.Errorf("ISO %s was created but upload response could not be recorded: %w", id, err)
						}
					}
				}
			} else if sourceURL != "" {
				if _, err := waitForISOReady(ctx, client, d); err != nil {
					return fmt.Errorf("ISO %s was created but URL import failed; the ISO remains in the controller: %w", id, err)
				}
			}
			if desiredVM != "" {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/isos/{id}/attach", d), map[string]any{"vm_id": desiredVM}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/projects/{project_id}/isos"),
		readWrapper: "isos",
		afterRead: func(ctx context.Context, d *schema.ResourceData, client *Client, obj map[string]any) error {
			attached := toString(obj["attached_vm_id"])
			if err := d.Set("vm_id", attached); err != nil {
				return err
			}
			return d.Set("attached_vm_id", attached)
		},
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if !d.HasChange("vm_id") {
				return nil
			}
			oldRaw, newRaw := d.GetChange("vm_id")
			oldVM, newVM := toString(oldRaw), toString(newRaw)
			if oldVM != "" && oldVM != newVM {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/isos/{id}/detach", d), nil, nil); err != nil && !isNotFound(err) {
					return err
				}
			}
			if newVM != "" && newVM != oldVM {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/isos/{id}/attach", d), map[string]any{"vm_id": newVM}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if attached := toString(d.Get("attached_vm_id")); attached != "" {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/isos/{id}/detach", d), nil, nil); err != nil && !isNotFound(err) {
					return err
				}
			}
			if err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/isos/{id}", d)); err != nil && !isNotFound(err) {
				return err
			}
			return nil
		},
		importFields: []string{"project_id"},
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(45 * time.Minute),
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
	})
	return res
}
