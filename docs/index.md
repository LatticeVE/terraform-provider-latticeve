---
page_title: "Provider: LatticeVE"
description: "Terraform provider for the LatticeVE /api/v1 control plane."
---

# LatticeVE Provider

The LatticeVE provider manages infrastructure and tenancy resources through the LatticeVE `/api/v1` HTTP API. It authenticates with a bearer API key (`lve_ak_...`) or OAuth2 bearer token.

## Example Usage

```hcl
terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = "http://127.0.0.1:8080"
  api_key  = var.latticeve_api_key
  ca_cert  = file("${path.module}/controller-ca.pem")
}
```

## Argument Reference

- `endpoint` (Optional) LatticeVE controller URL. Defaults to `LATTICEVE_ENDPOINT` or `http://127.0.0.1:8080`. Plaintext HTTP is only allowed for loopback hosts unless `allow_insecure_http` is set.
- `api_key` (Optional, Sensitive) LatticeVE API key or OAuth2 bearer token. Defaults to `LATTICEVE_API_KEY`. Prefer the environment variable over configuration files.
- `insecure` (Optional) Skip TLS certificate verification. Defaults to `LATTICEVE_INSECURE` or `false`. Emits a warning; prefer `ca_cert`.
- `ca_cert` (Optional) PEM-encoded CA certificate bundle for verifying the controller TLS certificate. Defaults to `LATTICEVE_CA_CERT`.
- `allow_insecure_http` (Optional) Allow plaintext HTTP to non-loopback controllers. Defaults to `LATTICEVE_ALLOW_INSECURE_HTTP` or `false`. Sends the API key in cleartext and emits a warning.

Non-loopback `http://` endpoints are rejected by default. The provider rejects endpoints with userinfo, query strings, or fragments, and does not follow HTTP redirects, so bearer credentials are not forwarded or downgraded.

Write-only attributes (`latticeve_storage_pool.backend_config.ceph_secret`, `latticeve_smtp_settings.password`, and `latticeve_oidc_provider.client_secret`) require Terraform or OpenTofu 1.11+ and are not stored in plan or state. Computed one-time secrets (`latticeve_ssh_key.private_key_pem`, `latticeve_api_key.secret`, `latticeve_host.enrollment_token`, `latticeve_k3s_cluster.join_token`) and ForceNew sensitive inputs (`latticeve_vm.cloud_init_user_data`, `latticeve_vpn_tunnel.pre_shared_key`) are stored in Terraform state; use encrypted remote state and restrict access to it.

## Resources

### Create-only resources

The current LatticeVE API has no DELETE endpoints for these resources. Terraform destroy removes them from state and emits a warning; the controller object remains.

- `latticeve_account`
- `latticeve_project`
- `latticeve_zone`
- `latticeve_host`
- `latticeve_storage_pool`
- `latticeve_provider_network` (state can be changed through the `/state` endpoint)
- `latticeve_template`
- `latticeve_vm_offering`
- `latticeve_network_offering`

### Managed resources

- `latticeve_vm`
- `latticeve_network`
- `latticeve_vpc`
- `latticeve_vpc_route`
- `latticeve_vpc_peering`
- `latticeve_security_group`
- `latticeve_security_group_rule`
- `latticeve_floating_ip`
- `latticeve_load_balancer`
- `latticeve_volume`
- `latticeve_volume_snapshot`
- `latticeve_vm_snapshot`
- `latticeve_k3s_cluster`
- `latticeve_ssh_key`
- `latticeve_api_key`
- `latticeve_instance_group`
- `latticeve_affinity_group`
- `latticeve_autoscale_group`
- `latticeve_iso`
- `latticeve_port_forwarding`
- `latticeve_vpn_tunnel`
- `latticeve_bgp_peer`
- `latticeve_oidc_provider`
- `latticeve_smtp_settings`
- `latticeve_project_member`
- `latticeve_account_member`

## Data Sources

- `latticeve_accounts`
- `latticeve_projects`
- `latticeve_zones`
- `latticeve_hosts`
- `latticeve_storage_pools`
- `latticeve_provider_networks`
- `latticeve_templates`
- `latticeve_vm_offerings`
- `latticeve_network_offerings`
- `latticeve_vms`
- `latticeve_networks`
- `latticeve_vpcs`
- `latticeve_security_groups`
- `latticeve_volumes`
- `latticeve_k3s_clusters`
- `latticeve_ssh_keys`
- `latticeve_instance_groups`
- `latticeve_affinity_groups`
- `latticeve_autoscale_groups`
- `latticeve_isos`
- `latticeve_floating_ips`
- `latticeve_load_balancers`
- `latticeve_port_forwarding`
- `latticeve_vpn_tunnels`
- `latticeve_bgp_peers`
- `latticeve_vpc_peerings`
- `latticeve_api_keys`
- `latticeve_oidc_providers`

## Import

Resources with parent IDs support Terraform import using `<parent-id>/<resource-id>`. Templates and offerings accept `<resource-id>` for global resources or `<project-id>/<resource-id>` for project-private resources.

## Limitations

- Create-only resources listed above cannot be deleted through Terraform.
- `latticeve_smtp_settings` is a singleton with no DELETE endpoint; Terraform destroy removes it from state and leaves the controller settings unchanged. It requires a system-admin API key.
- Template URL imports, volume transitions, and snapshot create/delete operations are polled until completion; other asynchronous API jobs still require a subsequent read to observe state.
- Firecracker k3s clusters do not support SSH keys. Setting `ssh_authorized_keys` or `ssh_key_ids` with `runtime = "firecracker"` is rejected at plan time.
- `latticeve_volume` exposes `source_snapshot_id` for cloning ready volume snapshots. `latticeve_volume_snapshot` and `latticeve_vm_snapshot` manage real host-side snapshots; VM snapshot memory capture (`include_memory = true`) is rejected by the controller and `quiesce = true` is supported on KVM.
- `latticeve_template` accepts `source_url` (public HTTPS, including presigned query strings) and optional `source_sha256` for asynchronous controller-side imports, or `image_file` for a direct upload. `image_file` must resolve to a regular non-empty file inside the provider working directory and at most 32 GiB. Symlinks escaping that directory, devices, FIFOs, and directories are rejected.
- Transient API failures (`408`, `429`, `500`, `502`, `503`, `504`, and transient network errors) are retried up to three times with bounded exponential backoff for idempotent requests and requests with an `Idempotency-Key`; `Retry-After` is honored up to 30 seconds.
- API error bodies are capped at 64 KiB, parsed as Problem Details, and sanitized; raw non-JSON error bodies are not echoed in diagnostics.
- Inputs such as URLs, CIDRs, IP addresses, ports, priorities, ASN/hold times, sizes, device names, and absolute storage paths are validated at plan time. OIDC endpoints require HTTPS, URLs fetched by the controller reject metadata, link-local, and loopback targets, and plaintext HTTP ISO URLs produce a warning.
