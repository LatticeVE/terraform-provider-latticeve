package main

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

type listDataSourceConfig struct {
	description string
	parents     []attrSpec
	idFilter    string
	path        func(*schema.ResourceData) string
	wrapper     string
	items       []attrSpec
	transform   func(map[string]any)
	filter      func(map[string]any, *schema.ResourceData) bool
}

func (cfg listDataSourceConfig) idFilterField() string {
	if cfg.idFilter != "" {
		return cfg.idFilter
	}
	return "id"
}

func computedAttrs(attrs []attrSpec) []attrSpec {
	out := make([]attrSpec, len(attrs))
	for i := range attrs {
		a := attrs[i]
		a.reqFlag = false
		a.optFlag = false
		a.compFlag = true
		a.replaceFlag = false
		a.defVal = nil
		a.noSend = true
		a.noCreate = true
		a.noUpdate = true
		if len(a.elemFields) > 0 {
			a.elemFields = computedAttrs(a.elemFields)
		}
		out[i] = a
	}
	return out
}

func newListDataSource(cfg listDataSourceConfig) *schema.Resource {
	parents := append([]attrSpec{}, cfg.parents...)
	idFilterField := cfg.idFilterField()
	parents = append(parents,
		field(kindString, idFilterField).optional().desc("Filter results by resource UUID."),
		field(kindString, "name").optional().desc("Filter results by resource name."),
	)
	parentSchema := buildSchema(parents)
	itemSchema := &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem:     &schema.Resource{Schema: buildSchema(computedAttrs(cfg.items))},
	}
	parentSchema["items"] = itemSchema

	return &schema.Resource{
		Description: cfg.description,
		Schema:      parentSchema,
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			data, err := client.Get(ctx, cfg.path(d), nil)
			if err != nil {
				return diag.FromErr(err)
			}
			rawItems, err := listItems(data, cfg.wrapper)
			if err != nil {
				return diag.FromErr(err)
			}
			filterID := toString(d.Get(cfg.idFilterField()))
			filterName := toString(d.Get("name"))
			filtered := make([]map[string]any, 0, len(rawItems))
			for _, item := range rawItems {
				if filterID != "" && toString(item["id"]) != filterID {
					continue
				}
				if filterName != "" && toString(item["name"]) != filterName {
					continue
				}
				if cfg.filter != nil && !cfg.filter(item, d) {
					continue
				}
				if cfg.transform != nil {
					cfg.transform(item)
				}
				filtered = append(filtered, item)
			}
			coerced, err := coerceValue(filtered, itemSchema)
			if err != nil {
				return diag.FromErr(err)
			}
			if err := d.Set("items", coerced); err != nil {
				return diag.FromErr(err)
			}
			d.SetId("latticeve")
			return nil
		},
	}
}

func dataSourceAccounts() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE accounts.",
		path:        pathTemplate("/api/v1/accounts"),
		wrapper:     "accounts",
		items:       []attrSpec{idAttr(), field(kindString, "name"), field(kindString, "state"), field(kindString, "created_at")},
	})
}

func dataSourceProjects() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE projects.",
		parents:     []attrSpec{field(kindString, "account_id").optional().desc("Filter by account UUID.")},
		path:        pathTemplate("/api/v1/projects"),
		wrapper:     "projects",
		items:       []attrSpec{idAttr(), field(kindString, "account_id"), field(kindString, "name"), field(kindString, "state"), field(kindString, "created_at")},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			accountID := toString(d.Get("account_id"))
			return accountID == "" || toString(item["account_id"]) == accountID
		},
	})
}

func dataSourceZones() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE zones.",
		path:        pathTemplate("/api/v1/zones"),
		wrapper:     "zones",
		items:       []attrSpec{idAttr(), field(kindString, "name"), field(kindString, "description"), field(kindString, "state"), field(kindString, "created_at")},
	})
}

func dataSourceHosts() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE hosts in a zone.",
		parents:     []attrSpec{field(kindString, "zone_id").required().desc("Zone UUID.")},
		path:        pathTemplate("/api/v1/zones/{zone_id}/hosts"),
		wrapper:     "hosts",
		items: []attrSpec{
			idAttr(), field(kindString, "zone_id"), field(kindString, "name"), field(kindString, "management_address"),
			field(kindString, "state"), field(kindInt, "cpus"), field(kindInt, "memory_bytes"), field(kindString, "architecture"),
			field(kindBool, "kvm_available"), field(kindString, "libvirt_version"), field(kindString, "agent_version"),
			field(kindString, "last_heartbeat_at"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceStoragePools() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE storage pools in a zone.",
		parents:     []attrSpec{field(kindString, "zone_id").required().desc("Zone UUID.")},
		path:        pathTemplate("/api/v1/zones/{zone_id}/storage-pools"),
		wrapper:     "storage_pools",
		items: []attrSpec{
			idAttr(), field(kindString, "zone_id"), field(kindString, "name"), field(kindString, "backend"),
			field(kindBool, "shared"), field(kindBool, "has_secret"),
			field(kindListObject, "backend_config").elem(storagePoolBackendConfigReadFields()...),
			field(kindInt, "capacity_bytes"), field(kindInt, "available_bytes"), field(kindInt, "reserved_bytes"),
			field(kindString, "state"), field(kindString, "last_reported_at"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
		transform: func(item map[string]any) {
			if cfg, ok := item["backend_config"].(map[string]any); ok && len(cfg) > 0 {
				item["backend_config"] = []any{cfg}
			} else {
				delete(item, "backend_config")
			}
		},
	})
}

func dataSourceProviderNetworks() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE provider networks in a zone.",
		parents:     []attrSpec{field(kindString, "zone_id").required().desc("Zone UUID.")},
		path:        pathTemplate("/api/v1/zones/{zone_id}/provider-networks"),
		wrapper:     "provider_networks",
		items: []attrSpec{
			idAttr(), field(kindString, "zone_id"), field(kindString, "name"), field(kindString, "physical_network"),
			field(kindInt, "vlan_id"), field(kindInt, "mtu"), field(kindString, "ipv4_cidr"), field(kindString, "ipv4_gateway"),
			field(kindString, "ipv4_allocation_start"), field(kindString, "ipv4_allocation_end"),
			field(kindString, "ipv6_prefix"), field(kindString, "ipv6_gateway"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceTemplates() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE VM templates.",
		parents: []attrSpec{
			field(kindString, "project_id").optional().desc("Project UUID; omit for global templates."),
			field(kindBool, "official_k3s_only").optional().desc("When true, return only templates from the official LatticeVE K3s image catalog."),
			field(kindString, "k3s_version").optional().desc("Filter official K3s templates by exact k3s_version."),
			field(kindString, "format").optional().desc("Filter templates by format (raw or firecracker_ext4)."),
		},
		path:    projectOrGlobalPath("/api/v1/templates", "/api/v1/projects/{project_id}/templates"),
		wrapper: "templates",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "image_ref"),
			field(kindString, "os_type"), field(kindString, "format"), field(kindString, "architecture"),
			field(kindInt, "minimum_cpus"), field(kindInt, "minimum_memory_bytes"),
			field(kindInt, "raw_size_bytes"), field(kindString, "raw_sha256"), field(kindString, "source_vm_id"),
			field(kindString, "import_error"), field(kindBool, "official_k3s"), field(kindString, "k3s_version"),
			field(kindString, "kernel_version"), field(kindString, "cilium_version"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			if d.Get("official_k3s_only").(bool) {
				official, _ := item["official_k3s"].(bool)
				if !official {
					return false
				}
			}
			if v := toString(d.Get("k3s_version")); v != "" && toString(item["k3s_version"]) != v {
				return false
			}
			if f := toString(d.Get("format")); f != "" && toString(item["format"]) != f {
				return false
			}
			return true
		},
	})
}

func dataSourceInstanceTypes() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE instance types.",
		parents:     []attrSpec{field(kindString, "project_id").optional().desc("Project UUID; omit for global instance types.")},
		path:        projectOrGlobalPath("/api/v1/instance-types", "/api/v1/projects/{project_id}/instance-types"),
		wrapper:     "instance_types",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindInt, "cpus"),
			field(kindInt, "memory_bytes"), field(kindInt, "root_disk_bytes"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceVMOfferings() *schema.Resource {
	ds := newListDataSource(listDataSourceConfig{
		description: "Deprecated: use `latticeve_instance_types` instead. Lists LatticeVE VM offerings.",
		parents:     []attrSpec{field(kindString, "project_id").optional().desc("Project UUID; omit for global offerings.")},
		path:        projectOrGlobalPath("/api/v1/vm-offerings", "/api/v1/projects/{project_id}/vm-offerings"),
		wrapper:     "offerings",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindInt, "cpus"),
			field(kindInt, "memory_bytes"), field(kindInt, "root_disk_bytes"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
	ds.DeprecationMessage = "Deprecated: use latticeve_instance_types instead."
	return ds
}

func dataSourceNetworkProfiles() *schema.Resource {
	ds := newListDataSource(listDataSourceConfig{
		description: "Deprecated: network topology and DHCP/RA are now configured directly on `latticeve_network`. Lists LatticeVE network profiles.",
		parents:     []attrSpec{field(kindString, "project_id").optional().desc("Project UUID; omit for global network profiles.")},
		path:        projectOrGlobalPath("/api/v1/network-profiles", "/api/v1/projects/{project_id}/network-profiles"),
		wrapper:     "network_profiles",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "topology"),
			field(kindBool, "ipv4_enabled"), field(kindBool, "ipv6_enabled"), field(kindBool, "dhcp4_enabled"),
			field(kindBool, "dhcp6_enabled"), field(kindBool, "ra_enabled"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
	ds.DeprecationMessage = "Deprecated: configure network topology and DHCP/RA directly on latticeve_network instead."
	return ds
}

func dataSourceNetworkOfferings() *schema.Resource {
	ds := newListDataSource(listDataSourceConfig{
		description: "Deprecated: configure network topology and DHCP/RA directly on `latticeve_network` (and list with `latticeve_networks`). Lists LatticeVE network offerings.",
		parents:     []attrSpec{field(kindString, "project_id").optional().desc("Project UUID; omit for global offerings.")},
		path:        projectOrGlobalPath("/api/v1/network-offerings", "/api/v1/projects/{project_id}/network-offerings"),
		wrapper:     "offerings",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "topology"),
			field(kindBool, "ipv4_enabled"), field(kindBool, "ipv6_enabled"), field(kindBool, "dhcp4_enabled"),
			field(kindBool, "dhcp6_enabled"), field(kindBool, "ra_enabled"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
	ds.DeprecationMessage = "Deprecated: configure network topology and DHCP/RA directly on latticeve_network (and list with latticeve_networks)."
	return ds
}

func dataSourceVMs() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE VMs in a project.",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "k3s_cluster_id").optional().desc("Filter by owning K3s cluster UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/vms"),
		wrapper: "vms",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "template_id"),
			field(kindString, "iso_id"), field(kindString, "offering_id"), field(kindString, "runtime"), field(kindString, "state"),
			field(kindInt, "cpus"), field(kindInt, "memory_bytes"), field(kindInt, "root_disk_bytes"),
			field(kindString, "host_id"), field(kindString, "storage_pool_id"), field(kindString, "preferred_storage_pool_id"),
			field(kindString, "root_disk_id"), field(kindFloat, "cpu_percent"), field(kindInt, "memory_used_bytes"),
			field(kindListString, "ip_addresses"), field(kindListString, "floating_ips"),
			field(kindString, "k3s_cluster_id"), field(kindString, "k3s_cluster_name"),
			field(kindInt, "desired_generation"), field(kindInt, "observed_generation"), field(kindString, "created_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			clusterID := toString(d.Get("k3s_cluster_id"))
			return clusterID == "" || toString(item["k3s_cluster_id"]) == clusterID
		},
	})
}

func dataSourceNetworks() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE project networks.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/networks"),
		wrapper:     "networks",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "offering_id"),
			field(kindString, "vpc_id"), field(kindString, "name"), field(kindString, "topology"),
			field(kindBool, "ipv4_enabled"), field(kindBool, "ipv6_enabled"),
			field(kindBool, "dhcp4_enabled"), field(kindBool, "dhcp6_enabled"), field(kindBool, "ra_enabled"),
			field(kindString, "ipv4_cidr"), field(kindString, "ipv4_gateway"),
			field(kindString, "ipv6_prefix"), field(kindString, "ipv6_gateway"), field(kindString, "provider_network_id"),
			field(kindString, "external_provider_network_id"), field(kindString, "snat_ip"), field(kindString, "state"),
			field(kindInt, "desired_generation"), field(kindInt, "observed_generation"), field(kindString, "created_at"),
		},
	})
}

func dataSourceVPCs() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE VPCs.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/vpcs"),
		wrapper:     "vpcs",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "name"),
			field(kindString, "cidr"), field(kindString, "external_provider_network_id"), field(kindString, "snat_ip"),
			field(kindString, "state"), field(kindInt, "desired_generation"), field(kindInt, "observed_generation"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceSecurityGroups() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE security groups.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/security-groups"),
		wrapper:     "security_groups",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "description"),
			field(kindString, "state"), field(kindInt, "desired_generation"), field(kindInt, "observed_generation"),
			field(kindListObject, "rules").elem(securityGroupRuleFields(true)...), field(kindListString, "port_ids"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceVolumes() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE volumes in a project.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/volumes"),
		wrapper:     "volumes",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "storage_pool_id"),
			field(kindString, "name"), field(kindInt, "size_bytes"), field(kindString, "format"), field(kindString, "state"),
			field(kindString, "attached_vm_id"), field(kindString, "device_name"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceK3sClusters() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE managed k3s clusters.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/k3s-clusters"),
		wrapper:     "clusters",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "network_id"), field(kindString, "storage_pool_id"),
			field(kindString, "name"), field(kindString, "runtime"), field(kindString, "architecture"), field(kindString, "cni"), field(kindString, "k3s_version"),
			field(kindString, "template_id"), field(kindString, "control_plane_offering_id"), field(kindString, "worker_offering_id"),
			field(kindInt, "control_plane_count"), field(kindInt, "worker_count"), field(kindBool, "autoscale_enabled"),
			field(kindInt, "min_workers"), field(kindInt, "max_workers"), field(kindInt, "scale_up_cpu_percent"),
			field(kindInt, "scale_down_cpu_percent"), field(kindInt, "cooldown_seconds"),
			field(kindBool, "auto_upgrade_enabled"), field(kindString, "upgrade_channel"), field(kindString, "last_upgraded_at"),
			field(kindBool, "auto_heal_enabled"), field(kindString, "last_healed_at"),
			field(kindString, "api_endpoint"),
			field(kindBool, "kubeconfig_ready"), field(kindString, "state"), field(kindInt, "desired_generation"),
			field(kindInt, "observed_generation"), field(kindString, "last_error"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceK3sNodePools() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists worker node pools for a LatticeVE K3s cluster.",
		idFilter:    "pool_id",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "cluster_id").required().desc("K3s cluster UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/k3s-clusters/{cluster_id}/node-pools"),
		wrapper: "node_pools",
		items: []attrSpec{
			idAttr(), field(kindString, "cluster_id"), field(kindString, "project_id"),
			field(kindString, "name"), field(kindString, "offering_id"), field(kindString, "architecture"),
			field(kindString, "template_id"), field(kindString, "storage_pool_id"),
			field(kindInt, "desired_count"), field(kindInt, "ready_count"),
			field(kindBool, "autoscale_enabled"), field(kindInt, "min_nodes"), field(kindInt, "max_nodes"),
			field(kindString, "last_scaled_at"), field(kindString, "last_scale_reason"),
			field(kindMapString, "labels"),
			field(kindListObject, "taints").elem(
				field(kindString, "key"), field(kindString, "value"), field(kindString, "effect"),
			),
			field(kindString, "state"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceSSHKeys() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE project SSH keys.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/ssh-keys"),
		wrapper:     "ssh_keys",
		items:       []attrSpec{idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "public_key"), field(kindString, "fingerprint"), field(kindString, "created_at")},
	})
}

func dataSourceInstanceGroups() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE instance groups.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/instance-groups"),
		wrapper:     "instance_groups",
		items:       []attrSpec{idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "description"), field(kindSetString, "vm_ids"), field(kindString, "created_at"), field(kindString, "updated_at")},
	})
}

func dataSourceAffinityGroups() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE affinity groups.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/affinity-groups"),
		wrapper:     "affinity_groups",
		items:       []attrSpec{idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "type"), field(kindString, "description"), field(kindSetString, "vm_ids"), field(kindString, "created_at"), field(kindString, "updated_at")},
	})
}

func dataSourceAutoScaleGroups() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE autoscale groups.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/autoscale-groups"),
		wrapper:     "autoscale_groups",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "template_id"),
			field(kindString, "offering_id"), field(kindString, "network_id"), field(kindString, "storage_pool_id"),
			field(kindInt, "min_members"), field(kindInt, "max_members"), field(kindInt, "desired_members"),
			field(kindInt, "current_members"), field(kindSetString, "vm_ids"), field(kindInt, "cooldown_seconds"),
			field(kindInt, "scale_up_cpu_percent"), field(kindInt, "scale_down_cpu_percent"),
			field(kindFloat, "last_avg_cpu_percent"), field(kindString, "last_scaled_at"), field(kindString, "last_scale_action"),
			field(kindString, "state"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceISOs() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE ISOs.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/isos"),
		wrapper:     "isos",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "url"),
			field(kindString, "os_type"), field(kindString, "architecture"), field(kindBool, "bootable"),
			field(kindInt, "size_bytes"), field(kindString, "raw_sha256"), field(kindBool, "stored"),
			field(kindBool, "importing"), field(kindString, "import_error"), field(kindString, "state"),
			field(kindString, "attached_vm_id"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceFloatingIPs() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE floating IPs.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/floating-ips"),
		wrapper:     "floating_ips",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "provider_network_id"),
			field(kindString, "network_id"), field(kindString, "address"), field(kindString, "port_id"), field(kindString, "fixed_ip"),
			field(kindString, "state"), field(kindInt, "desired_generation"), field(kindInt, "observed_generation"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceLoadBalancers() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE load balancers.",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "k3s_cluster_id").optional().desc("Filter load balancers synced for a K3s cluster UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/load-balancers"),
		wrapper: "load_balancers",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "vpc_id"),
			field(kindString, "network_id"), field(kindString, "k3s_cluster_id"), field(kindString, "k3s_service_namespace"),
			field(kindString, "k3s_service_name"), field(kindString, "k3s_port_name"),
			field(kindString, "name"), field(kindString, "vip"), field(kindString, "protocol"), field(kindInt, "vip_port"),
			field(kindListObject, "backends").elem(field(kindString, "ip"), field(kindInt, "port")),
			field(kindString, "state"), field(kindString, "ovn_error"), field(kindInt, "desired_generation"), field(kindInt, "observed_generation"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			clusterID := toString(d.Get("k3s_cluster_id"))
			return clusterID == "" || toString(item["k3s_cluster_id"]) == clusterID
		},
	})
}

func dataSourcePorts() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE OVN ports in a project network, including dual-stack IPv4 and IPv6 addresses.",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "network_id").required().desc("Network UUID."),
			field(kindString, "owner_type").optional().desc("Filter by owner type (vm, k3s_node, load_balancer)."),
			field(kindString, "owner_id").optional().desc("Filter by owner UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/networks/{network_id}/ports"),
		wrapper: "ports",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "network_id"),
			field(kindString, "owner_type"), field(kindString, "owner_id"), field(kindString, "mac_address"),
			field(kindListString, "ip_addresses"), field(kindString, "floating_ip"), field(kindString, "state"),
			field(kindInt, "desired_generation"), field(kindString, "created_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			if ot := toString(d.Get("owner_type")); ot != "" && toString(item["owner_type"]) != ot {
				return false
			}
			if oid := toString(d.Get("owner_id")); oid != "" && toString(item["owner_id"]) != oid {
				return false
			}
			return true
		},
	})
}

func dataSourcePortForwarding() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE port forwarding rules.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/port-forwarding"),
		wrapper:     "rules",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "floating_ip_id"), field(kindString, "name"),
			field(kindString, "protocol"), field(kindInt, "public_port"), field(kindString, "target_ip"),
			field(kindInt, "private_port"), field(kindString, "state"), field(kindString, "created_at"),
		},
	})
}

func dataSourceVPNTunnels() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE VPN tunnels.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/vpn-tunnels"),
		wrapper:     "tunnels",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "vpc_id"), field(kindString, "name"),
			field(kindString, "protocol"), field(kindString, "peer_gateway_ip"), field(kindString, "peer_cidr"),
			field(kindString, "ike_policy"), field(kindString, "esp_policy"), field(kindBool, "has_psk"),
			field(kindString, "state"), field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceBGPPeers() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE BGP peers.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/bgp-peers"),
		wrapper:     "peers",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "vpc_id"), field(kindString, "name"),
			field(kindInt, "local_asn"), field(kindInt, "peer_asn"), field(kindString, "peer_ip"),
			field(kindInt, "hold_time_seconds"), field(kindBool, "advertise_subnets"), field(kindString, "state"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceVPCPeerings() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE VPC peerings.",
		parents:     []attrSpec{field(kindString, "project_id").required().desc("Project UUID.")},
		path:        pathTemplate("/api/v1/projects/{project_id}/vpc-peerings"),
		wrapper:     "vpc_peerings",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "zone_id"), field(kindString, "name"),
			field(kindString, "vpc_a_id"), field(kindString, "vpc_b_id"), field(kindString, "transit_cidr"),
			field(kindString, "state"), field(kindInt, "desired_generation"), field(kindInt, "observed_generation"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceAPIKeys() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE API keys owned by the authenticated principal.",
		path:        pathTemplate("/api/v1/api-keys"),
		wrapper:     "api_keys",
		items: []attrSpec{
			idAttr(), field(kindString, "name"), field(kindString, "key_prefix"), field(kindString, "issuer"),
			field(kindString, "subject"), field(kindString, "principal_type"), field(kindString, "state"),
			field(kindString, "expires_at"), field(kindString, "last_used_at"), field(kindString, "created_at"),
		},
	})
}

func dataSourceOIDCProviders() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE SSO/OIDC providers.",
		path:        pathTemplate("/api/v1/cluster/oidc-providers"),
		wrapper:     "oidc_providers",
		items: []attrSpec{
			idAttr(), field(kindString, "name"), field(kindString, "display_name"), field(kindString, "preset"),
			field(kindString, "issuer"), field(kindString, "client_id"), field(kindBool, "has_client_secret"),
			field(kindString, "redirect_url"), field(kindString, "auth_url"), field(kindString, "token_url"),
			field(kindString, "jwks_url"), field(kindListString, "scopes"), field(kindBool, "enabled"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceSnapshotPolicies() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE scheduled snapshot retention policies in a project.",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "target_type").optional().desc("Filter by target type (vm or volume)."),
			field(kindString, "target_id").optional().desc("Filter by target VM or volume UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/snapshot-policies"),
		wrapper: "policies",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"), field(kindString, "target_type"),
			field(kindString, "target_id"), field(kindInt, "interval_minutes"), field(kindInt, "retention_count"),
			field(kindInt, "retention_days"), field(kindBool, "quiesce"), field(kindBool, "enabled"),
			field(kindString, "last_run_at"), field(kindString, "next_run_at"), field(kindString, "last_error"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			if tt := toString(d.Get("target_type")); tt != "" && toString(item["target_type"]) != tt {
				return false
			}
			if tid := toString(d.Get("target_id")); tid != "" && toString(item["target_id"]) != tid {
				return false
			}
			return true
		},
	})
}

func dataSourceAlertWebhooks() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists cluster-wide LatticeVE alert webhooks.",
		path:        pathTemplate("/api/v1/cluster/alert-webhooks"),
		wrapper:     "webhooks",
		items: []attrSpec{
			idAttr(), field(kindString, "name"), field(kindString, "url"), field(kindBool, "has_secret"),
			field(kindString, "min_severity"), field(kindListString, "categories"), field(kindBool, "enabled"),
			field(kindInt, "last_status_code"), field(kindString, "last_error"), field(kindString, "last_delivered_at"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceSecondaryStorage() *schema.Resource {
	attrs := []attrSpec{
		field(kindBool, "configured").computed().desc("True when the controller secondary storage store is configured."),
		field(kindString, "state").computed().desc("Secondary storage state: ready, unconfigured, or error."),
		field(kindString, "path").computed().desc("Controller filesystem directory backing Secondary Storage (LATTICEVE_TEMPLATE_STORE_DIR)."),
		field(kindString, "filesystem_type").computed().desc("Detected filesystem or mount type (for example nfs4, ext4, xfs, zfs)."),
		field(kindBool, "remote").computed().desc("True when the directory is mounted from a network filesystem (such as NFS, CIFS, or CephFS)."),
		field(kindInt, "total_bytes").computed().desc("Total capacity of the backing filesystem in bytes."),
		field(kindInt, "used_bytes").computed().desc("Used space on the backing filesystem in bytes."),
		field(kindInt, "available_bytes").computed().desc("Available space on the backing filesystem in bytes."),
		field(kindInt, "artifacts_bytes").computed().desc("Total bytes stored across templates, ISOs, and Firecracker kernels."),
		field(kindInt, "templates_count").computed().desc("Number of stored raw template files."),
		field(kindInt, "templates_bytes").computed().desc("Total bytes used by stored raw template files."),
		field(kindInt, "isos_count").computed().desc("Number of stored ISO images."),
		field(kindInt, "isos_bytes").computed().desc("Total bytes used by stored ISO images."),
		field(kindInt, "kernels_count").computed().desc("Number of stored Firecracker guest kernels."),
		field(kindInt, "kernels_bytes").computed().desc("Total bytes used by stored Firecracker guest kernels."),
		field(kindString, "error").computed().desc("Bounded error summary when state is error."),
	}
	return &schema.Resource{
		Description: "Reports live status, filesystem capacity, mount type, and artifact breakdown for the controller's Secondary Storage (templates, ISOs, and Firecracker kernels).",
		Schema:      buildSchema(attrs),
		ReadContext: func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
			client := meta.(*Client)
			data, err := client.Get(ctx, "/api/v1/secondary-storage", nil)
			if err != nil {
				return diag.FromErr(err)
			}
			obj, err := unwrapObject(data, "secondary_storage")
			if err != nil {
				return diag.FromErr(err)
			}
			if err := setAttrs(d, attrs, obj); err != nil {
				return diag.FromErr(err)
			}
			if path := toString(obj["path"]); path != "" {
				d.SetId(path)
			} else {
				d.SetId("secondary-storage")
			}
			return nil
		},
	}
}

func dataSourceBackupTargets() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists configured off-cluster backup targets (S3-compatible object stores and dedicated NFS exports).",
		idFilter:    "target_id",
		path:        pathTemplate("/api/v1/backup-targets"),
		wrapper:     "backup_targets",
		items: []attrSpec{
			field(kindString, "id"), field(kindString, "name"), field(kindString, "description"),
			field(kindString, "kind"), field(kindBool, "enabled"), field(kindBool, "is_default"),
			field(kindString, "s3_endpoint"), field(kindString, "s3_region"), field(kindString, "s3_bucket"),
			field(kindString, "s3_prefix"), field(kindString, "s3_access_key_id"),
			field(kindBool, "has_secret_key"), field(kindBool, "s3_force_path_style"),
			field(kindBool, "s3_insecure_skip_verify"), field(kindBool, "has_ca_cert"),
			field(kindString, "nfs_server"), field(kindString, "nfs_export_path"),
			field(kindString, "nfs_mount_options"), field(kindString, "nfs_local_path"),
			field(kindString, "last_tested_at"), field(kindBool, "last_test_ok"),
			field(kindString, "last_test_message"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
	})
}

func dataSourceBackupPolicies() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE scheduled off-cluster backup policies in a project.",
		idFilter:    "policy_id",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "source_type").optional().desc("Filter by source type (vm, volume, or k3s_cluster)."),
			field(kindString, "source_id").optional().desc("Filter by source VM, volume, or K3s cluster UUID."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/backup-policies"),
		wrapper: "backup_policies",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "name"),
			field(kindString, "source_type"), field(kindString, "source_id"),
			field(kindString, "backup_target_id"), field(kindInt, "interval_minutes"),
			field(kindInt, "retention_count"), field(kindInt, "retention_days"),
			field(kindBool, "quiesce"), field(kindBool, "enabled"),
			field(kindString, "last_run_at"), field(kindString, "next_run_at"),
			field(kindString, "last_error"),
			field(kindString, "created_at"), field(kindString, "updated_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			if st := toString(d.Get("source_type")); st != "" && toString(item["source_type"]) != st {
				return false
			}
			if sid := toString(d.Get("source_id")); sid != "" && toString(item["source_id"]) != sid {
				return false
			}
			return true
		},
	})
}

func dataSourceBackups() *schema.Resource {
	return newListDataSource(listDataSourceConfig{
		description: "Lists LatticeVE off-cluster backups in a project.",
		idFilter:    "backup_id",
		parents: []attrSpec{
			field(kindString, "project_id").required().desc("Project UUID."),
			field(kindString, "source_type").optional().desc("Filter by source type (vm, volume, or k3s_cluster)."),
			field(kindString, "source_id").optional().desc("Filter by source VM, volume, or K3s cluster UUID."),
			field(kindString, "state").optional().validateWith(validation.StringInSlice([]string{"queued", "running", "ready", "restoring", "deleting", "error"}, false)).desc("Filter by backup state (queued, running, ready, restoring, deleting, error). Deleted backups are not returned by the controller."),
		},
		path:    pathTemplate("/api/v1/projects/{project_id}/backups"),
		wrapper: "backups",
		items: []attrSpec{
			idAttr(), field(kindString, "project_id"), field(kindString, "policy_id"),
			field(kindString, "backup_target_id"), field(kindString, "source_type"),
			field(kindString, "source_id"), field(kindString, "source_name"),
			field(kindString, "source_zone_id"), field(kindString, "source_host_id"),
			field(kindString, "name"), field(kindString, "object_key"),
			field(kindInt, "size_bytes"), field(kindString, "sha256"),
			field(kindString, "state"), field(kindString, "error"),
			field(kindString, "created_at"), field(kindString, "completed_at"),
			field(kindString, "updated_at"),
		},
		filter: func(item map[string]any, d *schema.ResourceData) bool {
			if st := toString(d.Get("source_type")); st != "" && toString(item["source_type"]) != st {
				return false
			}
			if sid := toString(d.Get("source_id")); sid != "" && toString(item["source_id"]) != sid {
				return false
			}
			if s := toString(d.Get("state")); s != "" && toString(item["state"]) != s {
				return false
			}
			return true
		},
	})
}
