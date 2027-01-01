package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"endpoint": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("LATTICEVE_ENDPOINT", "http://127.0.0.1:8080"),
				Description: "LatticeVE controller URL. Plaintext HTTP is only allowed for loopback hosts unless `allow_insecure_http` is enabled. Can also be set with `LATTICEVE_ENDPOINT`.",
			},
			"api_key": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("LATTICEVE_API_KEY", ""),
				Description: "LatticeVE API key (`lve_ak_...`) or OAuth2 bearer token. Prefer `LATTICEVE_API_KEY` to keep it out of configuration files. Can also be set with `LATTICEVE_API_KEY`.",
			},
			"insecure": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: envBoolDefault("LATTICEVE_INSECURE", false),
				Description: "Skip TLS certificate verification. Prefer `ca_cert`. Emits a warning when enabled. Can also be set with `LATTICEVE_INSECURE`.",
			},
			"ca_cert": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("LATTICEVE_CA_CERT", ""),
				Description: "PEM-encoded CA certificate bundle used to verify the controller TLS certificate. Can also be set with `LATTICEVE_CA_CERT`.",
			},
			"allow_insecure_http": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: envBoolDefault("LATTICEVE_ALLOW_INSECURE_HTTP", false),
				Description: "Allow plaintext HTTP to non-loopback controllers. The API key will be sent unencrypted; use only on trusted networks. Can also be set with `LATTICEVE_ALLOW_INSECURE_HTTP`.",
			},
		},
		ResourcesMap: map[string]*schema.Resource{
			"latticeve_account":             resourceAccount(),
			"latticeve_project":             resourceProject(),
			"latticeve_zone":                resourceZone(),
			"latticeve_host":                resourceHost(),
			"latticeve_storage_pool":        resourceStoragePool(),
			"latticeve_provider_network":    resourceProviderNetwork(),
			"latticeve_template":            resourceTemplate(),
			"latticeve_instance_type":       resourceInstanceType(),
			"latticeve_vm_offering":         resourceVMOffering(),
			"latticeve_network_profile":     resourceNetworkProfile(),
			"latticeve_network_offering":    resourceNetworkOffering(),
			"latticeve_vm":                  resourceVM(),
			"latticeve_vm_nic":              resourceVMNIC(),
			"latticeve_host_pci_device":     resourceHostPCIDevice(),
			"latticeve_vm_pci_device":       resourceVMPCIDevice(),
			"latticeve_network":             resourceNetwork(),
			"latticeve_vpc":                 resourceVPC(),
			"latticeve_vpc_route":           resourceVPCRoute(),
			"latticeve_vpc_peering":         resourceVPCPeering(),
			"latticeve_security_group":      resourceSecurityGroup(),
			"latticeve_security_group_rule": resourceSecurityGroupRule(),
			"latticeve_floating_ip":         resourceFloatingIP(),
			"latticeve_load_balancer":       resourceLoadBalancer(),
			"latticeve_vpc_dns_record":      resourceVPCDNSRecord(),
			"latticeve_volume":              resourceVolume(),
			"latticeve_volume_snapshot":     resourceVolumeSnapshot(),
			"latticeve_vm_snapshot":         resourceVMSnapshot(),
			"latticeve_snapshot_policy":     resourceSnapshotPolicy(),
			"latticeve_backup_target":       resourceBackupTarget(),
			"latticeve_backup_policy":       resourceBackupPolicy(),
			"latticeve_k3s_cluster":         resourceK3sCluster(),
			"latticeve_k3s_node_pool":       resourceK3sNodePool(),
			"latticeve_ssh_key":             resourceSSHKey(),
			"latticeve_api_key":             resourceAPIKey(),
			"latticeve_instance_group":      resourceInstanceGroup(),
			"latticeve_affinity_group":      resourceAffinityGroup(),
			"latticeve_autoscale_group":     resourceAutoScaleGroup(),
			"latticeve_iso":                 resourceISO(),
			"latticeve_port_forwarding":     resourcePortForwarding(),
			"latticeve_vpn_tunnel":          resourceVPNTunnel(),
			"latticeve_bgp_peer":            resourceBGPPeer(),
			"latticeve_oidc_provider":       resourceOIDCProvider(),
			"latticeve_smtp_settings":       resourceSMTPSettings(),
			"latticeve_alert_webhook":       resourceAlertWebhook(),
			"latticeve_project_member":      resourceProjectMember(),
			"latticeve_account_member":      resourceAccountMember(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"latticeve_accounts":          dataSourceAccounts(),
			"latticeve_projects":          dataSourceProjects(),
			"latticeve_zones":             dataSourceZones(),
			"latticeve_hosts":             dataSourceHosts(),
			"latticeve_storage_pools":     dataSourceStoragePools(),
			"latticeve_secondary_storage": dataSourceSecondaryStorage(),
			"latticeve_provider_networks": dataSourceProviderNetworks(),
			"latticeve_templates":         dataSourceTemplates(),
			"latticeve_instance_types":    dataSourceInstanceTypes(),
			"latticeve_vm_offerings":      dataSourceVMOfferings(),
			"latticeve_network_profiles":  dataSourceNetworkProfiles(),
			"latticeve_network_offerings": dataSourceNetworkOfferings(),
			"latticeve_vms":               dataSourceVMs(),
			"latticeve_networks":          dataSourceNetworks(),
			"latticeve_ports":             dataSourcePorts(),
			"latticeve_vpcs":              dataSourceVPCs(),
			"latticeve_vpc_dns_records":   dataSourceVPCDNSRecords(),
			"latticeve_host_pci_devices":  dataSourceHostPCIDevices(),
			"latticeve_pci_devices":       dataSourcePCIDevices(),
			"latticeve_security_groups":   dataSourceSecurityGroups(),
			"latticeve_volumes":           dataSourceVolumes(),
			"latticeve_snapshot_policies": dataSourceSnapshotPolicies(),
			"latticeve_backup_targets":    dataSourceBackupTargets(),
			"latticeve_backup_policies":   dataSourceBackupPolicies(),
			"latticeve_backups":           dataSourceBackups(),
			"latticeve_k3s_clusters":      dataSourceK3sClusters(),
			"latticeve_k3s_node_pools":    dataSourceK3sNodePools(),
			"latticeve_ssh_keys":          dataSourceSSHKeys(),
			"latticeve_instance_groups":   dataSourceInstanceGroups(),
			"latticeve_affinity_groups":   dataSourceAffinityGroups(),
			"latticeve_autoscale_groups":  dataSourceAutoScaleGroups(),
			"latticeve_isos":              dataSourceISOs(),
			"latticeve_floating_ips":      dataSourceFloatingIPs(),
			"latticeve_load_balancers":    dataSourceLoadBalancers(),
			"latticeve_port_forwarding":   dataSourcePortForwarding(),
			"latticeve_vpn_tunnels":       dataSourceVPNTunnels(),
			"latticeve_bgp_peers":         dataSourceBGPPeers(),
			"latticeve_vpc_peerings":      dataSourceVPCPeerings(),
			"latticeve_api_keys":          dataSourceAPIKeys(),
			"latticeve_oidc_providers":    dataSourceOIDCProviders(),
			"latticeve_alert_webhooks":    dataSourceAlertWebhooks(),
		},
		ConfigureContextFunc: configureProvider,
	}
}

func envBoolDefault(name string, fallback bool) schema.SchemaDefaultFunc {
	return func() (interface{}, error) {
		raw, ok := os.LookupEnv(name)
		if !ok || strings.TrimSpace(raw) == "" {
			return fallback, nil
		}
		value, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return nil, fmt.Errorf("%s must be a boolean: %w", name, err)
		}
		return value, nil
	}
}

func configureProvider(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	endpoint := strings.TrimSpace(d.Get("endpoint").(string))
	apiKey := strings.TrimSpace(d.Get("api_key").(string))
	insecure := d.Get("insecure").(bool)
	caCert := strings.TrimSpace(d.Get("ca_cert").(string))
	allowInsecureHTTP := d.Get("allow_insecure_http").(bool)

	if endpoint == "" {
		return nil, diag.Errorf("endpoint is required: set the provider `endpoint` argument or LATTICEVE_ENDPOINT")
	}
	if apiKey == "" {
		return nil, diag.Errorf("api_key is required: create an API key in the LatticeVE console and set `api_key` or LATTICEVE_API_KEY")
	}

	client, err := NewClient(ClientConfig{
		Endpoint:          endpoint,
		APIKey:            apiKey,
		Insecure:          insecure,
		AllowInsecureHTTP: allowInsecureHTTP,
		CACertPEM:         caCert,
		ProviderVersion:   version,
	})
	if err != nil {
		return nil, diag.FromErr(err)
	}

	var diags diag.Diagnostics
	if insecure {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "TLS certificate verification is disabled",
			Detail:   "The provider is configured with insecure = true. Prefer configuring ca_cert with the controller's CA certificate instead of disabling TLS verification.",
		})
	}
	if allowInsecureHTTP && isNonLoopbackHTTP(endpoint) {
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Plaintext HTTP is enabled for a non-loopback controller",
			Detail:   "The API key and all API traffic are sent unencrypted over the network. Use HTTPS unless you are on a trusted, isolated network.",
		})
	}
	return client, diags
}
