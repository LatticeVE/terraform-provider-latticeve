package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceVMNIC() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project owning the VM and network."),
		field(kindString, "vm_id").required().forceNew().skipCreate().validateWith(validateUUIDString).desc("Stopped non-K3s VM UUID to attach this interface to."),
		field(kindString, "network_id").required().forceNew().validateWith(validateUUIDString).desc("Project network UUID in the same zone as the VM."),
		field(kindString, "owner_type").computed().desc("Port owner type (vm)."),
		field(kindString, "owner_id").computed().desc("Port owner UUID (VM UUID)."),
		field(kindString, "mac_address").computed().desc("Assigned guest MAC address."),
		field(kindListString, "ip_addresses").computed().desc("Allocated IP addresses on this interface."),
		field(kindString, "floating_ip").computed().desc("Associated floating IP, if any."),
		field(kindString, "state").computed().desc("Port state."),
		field(kindInt, "desired_generation").computed().desc("Desired OVN generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages an additional network interface (`eth1`–`eth7`) attached to a stopped non-K3s LatticeVE VM. Supports Multi-NIC appliances, DMZ/private tiers, and dedicated storage networks.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vms/{vm_id}/nics"),
		createWrapper: "nic",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vms/{vm_id}/nics"),
		readWrapper:   "nics",
		deleteCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			err := client.Delete(ctx, resolvePath("/api/v1/projects/{project_id}/vms/{vm_id}/nics/{id}", d))
			if isNotFound(err) {
				return nil
			}
			return err
		},
		importFields: []string{"project_id", "vm_id"},
	})
}
