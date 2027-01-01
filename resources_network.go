package main

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func securityGroupRuleFields(computed bool) []attrSpec {
	fields := []attrSpec{
		field(kindString, "id").computed(),
		field(kindString, "project_id").computed(),
		field(kindString, "security_group_id").computed(),
		field(kindString, "direction").computed(),
		field(kindInt, "priority").computed(),
		field(kindString, "action").computed(),
		field(kindString, "protocol").computed(),
		field(kindString, "remote_cidr").computed(),
		field(kindInt, "port_start").computed(),
		field(kindInt, "port_end").computed(),
		field(kindString, "created_at").computed(),
	}
	if computed {
		return fields
	}
	return fields
}

func resourceSecurityGroup() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the security group."),
		field(kindString, "name").required().forceNew().desc("Security group name."),
		field(kindString, "description").optional().forceNew().desc("Description."),
		field(kindString, "state").computed().desc("Security group state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindListObject, "rules").computed().elem(securityGroupRuleFields(true)...).desc("Rules attached to the group."),
		field(kindListString, "port_ids").computed().desc("Ports attached to the group."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE security group. Add rules with latticeve_security_group_rule.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/security-groups"),
		createWrapper: "security_group",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/security-groups/{id}"),
		readWrapper:   "security_group",
		readSingle:    true,
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/security-groups/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
	})
}

func resourceSecurityGroupRule() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the security group."),
		field(kindString, "security_group_id").required().forceNew().skipCreate().desc("Security group UUID."),
		field(kindString, "direction").required().forceNew().validateWith(validation.StringInSlice([]string{"ingress", "egress"}, false)).desc("Traffic direction: ingress or egress."),
		field(kindInt, "priority").required().forceNew().validateWith(validation.IntBetween(4, 32767)).desc("Rule priority (4-32767; 0-3 reserved for default/infra policies)."),
		field(kindString, "action").required().forceNew().validateWith(validation.StringInSlice([]string{"allow", "deny"}, false)).desc("Rule action: allow or deny."),
		field(kindString, "protocol").required().forceNew().validateWith(validation.StringInSlice([]string{"any", "tcp", "udp", "icmp", "icmpv6"}, false)).desc("Protocol: any, tcp, udp, icmp, or icmpv6."),
		field(kindString, "remote_cidr").required().forceNew().validateWith(validateIPv4OrIPv6CIDR).desc("Remote CIDR."),
		field(kindInt, "port_start").optional().forceNew().validateWith(validation.IntBetween(1, 65535)).desc("Start port (tcp/udp)."),
		field(kindInt, "port_end").optional().forceNew().validateWith(validation.IntBetween(1, 65535)).desc("End port (tcp/udp)."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a rule in a LatticeVE security group.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/security-groups/{security_group_id}/rules"),
		createWrapper: "rule",
		readCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) (bool, error) {
			data, err := client.Get(ctx, resolvePath("/api/v1/projects/{project_id}/security-groups/{security_group_id}", d), nil)
			if err != nil {
				if isNotFound(err) {
					return false, nil
				}
				return false, err
			}
			group, err := unwrapObject(data, "security_group")
			if err != nil {
				return false, err
			}
			rawVal, hasRules := group["rules"]
			if !hasRules || rawVal == nil {
				return false, nil
			}
			rawRules, ok := rawVal.([]any)
			if !ok {
				return false, fmt.Errorf("security group %s returned unexpected rules field (%T)", toString(d.Get("security_group_id")), rawVal)
			}
			for _, raw := range rawRules {
				rule, ok := raw.(map[string]any)
				if !ok {
					return false, fmt.Errorf("security group %s returned malformed rule entry (%T)", toString(d.Get("security_group_id")), raw)
				}
				if toString(rule["id"]) != d.Id() {
					continue
				}
				if err := setAttrs(d, attrs, rule); err != nil {
					return false, err
				}
				return true, nil
			}
			return false, nil
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/security-groups/{security_group_id}/rules/{id}"),
		importFields: []string{"project_id", "security_group_id"},
	})
}

func resourceFloatingIP() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the floating IP."),
		field(kindString, "zone_id").required().forceNew().desc("Zone UUID."),
		field(kindString, "provider_network_id").required().forceNew().desc("Provider network UUID."),
		field(kindString, "address").optional().computed().forceNew().validateWith(validateIPv4Address).desc("Requested or allocated IPv4 address."),
		field(kindString, "port_id").optional().desc("Port UUID to associate with the floating IP."),
		field(kindString, "network_id").computed().desc("Associated project network UUID."),
		field(kindString, "fixed_ip").computed().desc("Associated fixed IP."),
		field(kindString, "state").computed().desc("Floating IP state."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE floating IP and optional port association.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/floating-ips"),
		createWrapper: "floating_ip",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/floating-ips"),
		readWrapper:   "floating_ips",
		afterRead: func(ctx context.Context, d *schema.ResourceData, client *Client, obj map[string]any) error {
			if portID := toString(obj["port_id"]); portID != "" {
				return d.Set("port_id", portID)
			}
			return d.Set("port_id", "")
		},
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if !d.HasChange("port_id") {
				return nil
			}
			desired := toString(d.Get("port_id"))
			if desired != "" {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/floating-ips/{id}/associate", d), map[string]any{"port_id": desired}, nil); err != nil {
					return err
				}
			} else {
				if _, err := client.Post(ctx, resolvePath("/api/v1/projects/{project_id}/floating-ips/{id}/disassociate", d), nil, nil); err != nil && !isNotFound(err) {
					return err
				}
			}
			return nil
		},
		deletePath:   pathTemplate("/api/v1/projects/{project_id}/floating-ips/{id}"),
		waitDelete:   true,
		importFields: []string{"project_id"},
	})
}

func resourceLoadBalancer() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the load balancer."),
		field(kindString, "vpc_id").required().forceNew().desc("VPC UUID."),
		field(kindString, "name").required().forceNew().desc("Load balancer name."),
		field(kindString, "vip").required().forceNew().validateWith(validateIPv4Address).desc("Virtual IPv4 address."),
		field(kindString, "protocol").required().forceNew().validateWith(validation.StringInSlice([]string{"tcp", "udp"}, false)).desc("Protocol: tcp or udp."),
		field(kindInt, "vip_port").required().forceNew().validateWith(validation.IntBetween(1, 65535)).desc("VIP port (1-65535)."),
		field(kindSetObject, "backends").required().elem(
			field(kindString, "ip").required().validateWith(validateIPv4Address).desc("Backend IPv4 address."),
			field(kindInt, "port").required().validateWith(validation.IntBetween(1, 65535)).desc("Backend port."),
		).desc("Backend targets."),
		field(kindString, "zone_id").computed().desc("Zone UUID."),
		field(kindString, "network_id").computed().desc("Project network UUID for standalone or K3s-synced load balancers."),
		field(kindString, "k3s_cluster_id").computed().desc("Owning K3s cluster UUID when synced from a Kubernetes LoadBalancer Service."),
		field(kindString, "k3s_service_namespace").computed().desc("Kubernetes Service namespace when synced from a K3s cluster."),
		field(kindString, "k3s_service_name").computed().desc("Kubernetes Service name when synced from a K3s cluster."),
		field(kindString, "k3s_port_name").computed().desc("Kubernetes Service port name when synced from a K3s cluster."),
		field(kindString, "state").computed().desc("Load balancer state."),
		field(kindString, "ovn_error").computed().desc("Last OVN reconciliation error, if any."),
		field(kindInt, "desired_generation").computed().desc("Desired state generation."),
		field(kindInt, "observed_generation").computed().desc("Observed state generation."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE OVN L4 load balancer.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/load-balancers"),
		createWrapper: "load_balancer",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/load-balancers"),
		readWrapper:   "load_balancers",
		updatePath:    pathTemplate("/api/v1/projects/{project_id}/load-balancers/{id}"),
		updateMethod:  "PUT",
		updateFields:  []string{"backends"},
		updateWrapper: "load_balancer",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/load-balancers/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
	})
}

func resourcePortForwarding() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the rule."),
		field(kindString, "floating_ip_id").required().forceNew().desc("Floating IP UUID."),
		field(kindString, "name").required().forceNew().desc("Rule name."),
		field(kindString, "protocol").required().forceNew().validateWith(validation.StringInSlice([]string{"tcp", "udp"}, false)).desc("Protocol: tcp or udp."),
		field(kindInt, "public_port").required().forceNew().validateWith(validation.IntBetween(1, 65535)).desc("Public port."),
		field(kindString, "target_ip").required().forceNew().validateWith(validateIPv4Address).desc("Private target IPv4 address."),
		field(kindInt, "private_port").required().forceNew().validateWith(validation.IntBetween(1, 65535)).desc("Private target port."),
		field(kindString, "state").computed().desc("Rule state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE port forwarding rule.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/port-forwarding"),
		createWrapper: "rule",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/port-forwarding"),
		readWrapper:   "rules",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/port-forwarding/{id}"),
		waitDelete:    true,
		importFields:  []string{"project_id"},
	})
}

func resourceVPNTunnel() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the tunnel."),
		field(kindString, "vpc_id").required().forceNew().desc("VPC UUID."),
		field(kindString, "name").required().forceNew().desc("Tunnel name."),
		field(kindString, "protocol").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"ipsec", "wireguard"}, false)).desc("Tunnel protocol: ipsec or wireguard."),
		field(kindString, "peer_gateway_ip").required().forceNew().validateWith(validateIPv4Address).desc("Peer gateway IPv4 address."),
		field(kindString, "peer_cidr").required().forceNew().validateWith(validateIPv4CIDR).desc("Peer IPv4 CIDR."),
		field(kindString, "ike_policy").optional().computed().forceNew().desc("IKE policy."),
		field(kindString, "esp_policy").optional().computed().forceNew().desc("ESP policy."),
		field(kindString, "pre_shared_key").optional().sensitive().writeOnly().desc("Pre-shared key. Write-only; not stored in Terraform state. Change pre_shared_key_version to replace the tunnel with a new key."),
		field(kindString, "pre_shared_key_version").optional().forceNew().notSent().desc("Arbitrary version tag; change to replace the tunnel and apply a new write-only pre_shared_key."),
		field(kindBool, "has_psk").computed().desc("Whether a pre-shared key is configured."),
		field(kindString, "state").computed().desc("Tunnel state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE site-to-site VPN tunnel.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/vpn-tunnels"),
		createWrapper: "tunnel",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/vpn-tunnels"),
		readWrapper:   "tunnels",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/vpn-tunnels/{id}"),
		importFields:  []string{"project_id"},
	})
}

func resourceBGPPeer() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").required().forceNew().skipCreate().desc("Project owning the peer."),
		field(kindString, "vpc_id").required().forceNew().desc("VPC UUID."),
		field(kindString, "name").required().forceNew().desc("Peer name."),
		field(kindInt, "local_asn").required().forceNew().validateWith(validateIntRange(1, 4294967295)).desc("Local ASN."),
		field(kindInt, "peer_asn").required().forceNew().validateWith(validateIntRange(1, 4294967295)).desc("Peer ASN."),
		field(kindString, "peer_ip").required().forceNew().validateWith(validateIPv4Address).desc("Peer IPv4 address."),
		field(kindInt, "hold_time_seconds").optional().computed().forceNew().validateWith(validateBGPHoldTime).desc("BGP hold time in seconds."),
		field(kindBool, "advertise_subnets").optional().computed().forceNew().desc("Advertise VPC subnets."),
		field(kindString, "state").computed().desc("Peer state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE BGP peer on a VPC router.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/projects/{project_id}/bgp-peers"),
		createWrapper: "peer",
		readPath:      pathTemplate("/api/v1/projects/{project_id}/bgp-peers"),
		readWrapper:   "peers",
		deletePath:    pathTemplate("/api/v1/projects/{project_id}/bgp-peers/{id}"),
		importFields:  []string{"project_id"},
	})
}
