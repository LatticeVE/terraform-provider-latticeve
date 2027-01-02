# terraform-provider-latticeve

Terraform and OpenTofu provider for [LatticeVE](https://github.com/LatticeVE/LatticeVE). It manages accounts, projects, zones, hosts, storage, VMs, networking, volumes, snapshots, K3s clusters, and compute groups through the LatticeVE `/api/v1` HTTP API.

## Requirements

- Terraform 1.11+ or OpenTofu 1.11+ (required for write-only secret attributes)
- A reachable LatticeVE controller
- A LatticeVE API key (`lve_ak_...`) or OAuth2 bearer token
- Go 1.27.5+ when building from source
- A 64-bit platform for released provider binaries

## Compatibility

| Provider version | Supported LatticeVE controller | Notes |
| --- | --- | --- |
| `0.8.x` | `0.8.x` | Adds configurable `timeouts` blocks on all long-running resources (`vm`, `k3s_cluster`, `k3s_node_pool`, `volume`, `volume_snapshot`, `vm_snapshot`, `template`, `iso`, `vpc`, `network`), waits for `queued`/`provisioning` states on VM create, fixes `latticeve_volume.device_name` drift, and adds full-coverage scenario blueprints + live E2E runner. |
| `0.7.x` | `0.7.x` | Adds off-cluster backup targets (`latticeve_backup_target`, `latticeve_backup_targets`), scheduled backup policies and backup listings (`latticeve_backup_policy`, `latticeve_backup_policies`, `latticeve_backups`), direct VM clone (`latticeve_vm.source_vm_id` / `source_snapshot_id`), and template export from VMs or snapshots (`latticeve_template.source_vm_id` / `source_snapshot_id`). |
| `0.6.x` | `0.6.x` | Full support for VM resize, `latticeve_vm_nic`, UEFI/Secure Boot/vTPM, ISOs, data disks, deleting unused global instance types, native OVN internal VPC DNS (`latticeve_vpc_dns_record`), KVM GPU/PCIe VFIO passthrough (`latticeve_host_pci_device`, `latticeve_vm_pci_device`, `latticeve_vm.pci_device_ids`), K3s auto-heal (`auto_heal_enabled`, `last_healed_at`), and multiple K3s worker node pools (`latticeve_k3s_node_pool`, `latticeve_k3s_node_pools`). Core endpoints remain compatible with `0.2.x` where available. |
| `0.2.x` | `0.2.x` | Matches the `0.2.x` controller API surface. |
| `0.1.0` | `0.1.x` | Initial provider release. |

## Installation

When the provider is published to the Terraform Registry, configure it with:

```hcl
terraform {
  required_providers {
    latticeve = {
      source  = "latticeve/latticeve"
      version = "~> 0.8.0"
    }
  }
}
```

For local development, build the provider and point Terraform or OpenTofu at the directory containing the binary:

```sh
go build -o terraform-provider-latticeve .
```

```hcl
# terraform.rc or ~/.terraformrc
provider_installation {
  dev_overrides {
    "latticeve/latticeve" = "/absolute/path/to/provider-dir"
  }
  direct {}
}
```

Set `TF_CLI_CONFIG_FILE=/absolute/path/to/terraform.rc`, use `source = "latticeve/latticeve"` in `required_providers`, and run `terraform apply`. With dev overrides you can skip `terraform init`.

## Provider Configuration

```hcl
provider "latticeve" {
  endpoint = "https://latticeve.example.com:8443"
  api_key  = var.latticeve_api_key
  ca_cert  = file("${path.module}/controller-ca.pem")
}
```

| Argument | Environment variable | Default | Description |
| --- | --- | --- | --- |
| `endpoint` | `LATTICEVE_ENDPOINT` | `http://127.0.0.1:8080` | LatticeVE controller base URL. Plaintext HTTP is only allowed for loopback hosts unless `allow_insecure_http` is set. |
| `api_key` | `LATTICEVE_API_KEY` | none (required) | API key or OAuth2 bearer token. Prefer the environment variable over configuration files. |
| `insecure` | `LATTICEVE_INSECURE` | `false` | Skip TLS certificate verification. Emits a warning; prefer `ca_cert`. |
| `ca_cert` | `LATTICEVE_CA_CERT` | none | PEM-encoded CA certificate bundle for verifying the controller TLS certificate. |
| `allow_insecure_http` | `LATTICEVE_ALLOW_INSECURE_HTTP` | `false` | Allow plaintext HTTP to non-loopback controllers. Sends the API key in cleartext and emits a warning. |

The provider rejects non-loopback `http://` endpoints by default, rejects endpoints containing userinfo, query strings, or fragments, and does not follow HTTP redirects, so bearer credentials are not forwarded or downgraded.

### Secret and state handling

Write-only attributes (`latticeve_storage_pool.backend_config.ceph_secret`, `latticeve_backup_target.s3_secret_access_key`, `latticeve_backup_target.s3_ca_cert_pem`, `latticeve_vpn_tunnel.pre_shared_key`, `latticeve_smtp_settings.password`, `latticeve_oidc_provider.client_secret`, and `latticeve_alert_webhook.secret`) require Terraform or OpenTofu 1.11+ and are not stored in plan or state. Use their companion `*_version` attributes (e.g. `client_secret_version`, `secret_version`, `password_version`, `pre_shared_key_version`, `s3_secret_access_key_version`, `s3_ca_cert_pem_version`) to trigger standalone secret rotation or replacement.

Computed one-time secrets (`latticeve_ssh_key.private_key_pem`, `latticeve_api_key.secret`, `latticeve_host.enrollment_token`, and `latticeve_k3s_cluster.join_token`) and ForceNew sensitive inputs (`latticeve_vm.cloud_init_user_data`) are stored in Terraform state. Use encrypted remote state and restrict access to it.

## Documentation

- [Provider documentation](docs/index.md)
- [Resource documentation](docs/resources)
- [Data source documentation](docs/data-sources)
- [Examples](examples)

Generated documentation is checked in under `docs/` and validated in CI.

## Resource Coverage

Resources are grouped by LatticeVE API area:

- **Access, tenancy, and observability:** accounts, account/project members, projects, API keys, SSH keys, OIDC providers, SMTP settings, and alert webhooks
- **Infrastructure:** zones, hosts, storage pools, provider networks, networks, network profiles (`latticeve_network_profile`; `latticeve_network_offering` is deprecated), templates, instance types (`latticeve_instance_type`; `latticeve_vm_offering` is deprecated), and ISOs
- **Networking:** VPCs, VPC routes, VPC peerings, VPC DNS records (`latticeve_vpc_dns_record`), security groups and rules, floating IPs, load balancers, port forwarding, VPN tunnels, and BGP peers
- **Compute, storage, and K3s:** VMs (including in-place `offering_id` resize, `firmware`, `tpm_enabled`, `additional_network_ids`, and `pci_device_ids`), secondary VM NICs (`latticeve_vm_nic`), host/VM PCI/GPU passthrough (`latticeve_host_pci_device`, `latticeve_vm_pci_device`), instance groups, affinity groups, autoscale groups, K3s clusters, volumes, volume snapshots, VM snapshots, and snapshot policies

List data sources cover the corresponding resources (plus `latticeve_ports` for OVN port and dual-stack IP inspection). `latticeve_vms` and `latticeve_load_balancers` support filtering by `k3s_cluster_id`, and `latticeve_templates` supports filtering by `official_k3s_only`, `k3s_version`, and `format`.

### Create-only resources

The current LatticeVE API does not expose DELETE endpoints for `latticeve_account`, `latticeve_host`, `latticeve_storage_pool`, `latticeve_provider_network`, or global `latticeve_network_profile` / `latticeve_network_offering`. Unused global `latticeve_instance_type` and deprecated `latticeve_vm_offering` resources support real deletion, and project-private network profiles and deprecated offerings support real deletion when unused. Terraform `destroy` removes remaining global create-only resources from state and emits a warning; the controller objects remain. `latticeve_project` and `latticeve_zone` support real deletion when empty.

`latticeve_smtp_settings` is also a singleton with no DELETE endpoint. It requires a system-admin API key; `destroy` removes it from state and leaves the controller settings unchanged.

### Notable behavior

- `latticeve_vm` sends an `Idempotency-Key` on create, supports in-place `offering_id` resize (stopped non-K3s VMs) via `POST /api/v1/projects/{project_id}/vms/{id}/resize`, accepts `firmware` (`bios`, `uefi`, `uefi_secure`), `tpm_enabled`, and `additional_network_ids`, and deletes through `POST /api/v1/projects/{project_id}/vms/{id}/actions` with `{"action":"delete"}`.
- `latticeve_vm_nic` manages secondary NICs (`eth1`–`eth7`) attached to existing VMs.
- `latticeve_k3s_cluster` scales and upgrades through the `/scale` endpoint and supports `auto_upgrade_enabled`, `upgrade_channel` (`stable`, `latest`, or `patch`), computed `last_upgraded_at`, opt-in `auto_heal_enabled`, and computed `last_healed_at`.
- Firecracker K3s clusters do not support SSH keys. Setting `ssh_authorized_keys` or `ssh_key_ids` with `runtime = "firecracker"` is rejected at plan time; when `runtime` is omitted, the controller derives it from the template format.
- `latticeve_provider_network` starts disabled on creation. Set `state = "enabled"` to activate it.
- `latticeve_template` accepts an asynchronous `source_url` (public HTTPS, including presigned URLs; optional `source_sha256`) or an `image_file` streamed during creation. URL imports wait for `ready` or `error`. `image_file` must resolve to a regular non-empty file inside the provider working directory and at most 32 GiB.
- `latticeve_volume` supports resize, attach, and detach, including asynchronous online KVM operations, and accepts `source_snapshot_id` to clone a ready snapshot. The provider waits for transitional volume states to settle.
- `latticeve_volume_snapshot` and `latticeve_vm_snapshot` create host-side snapshots asynchronously and wait for `ready` or a bounded controller error. VM snapshots capture the root disk and attached data volumes; `include_memory = true` is rejected and `quiesce = true` freezes guest filesystems on KVM.
- `latticeve_instance_group`, `latticeve_affinity_group`, and `latticeve_autoscale_group` manage membership/scale settings through their dedicated endpoints.
- `latticeve_alert_webhook` requires an `https://` destination URL (matching the controller requirement).
- `offering_id` (`control_plane_offering_id` and `worker_offering_id` on K3s clusters) is frozen as the canonical v1 attribute name for instance types (matching `/api/v1/instance-types`). The controller also accepts `instance_type_id` input aliases on compute write APIs.
- Asynchronous deletions for VMs, volumes, networks, VPCs, VPC peerings, K3s clusters, security groups, floating IPs, load balancers, and port-forwarding rules are polled until the resource disappears or reports an error.
- Transient API failures (`408`, `429`, `500`, `502`, `503`, `504`, and transient network errors) are retried up to three times with bounded exponential backoff for idempotent requests and requests carrying an `Idempotency-Key`. `Retry-After` is honored up to 30 seconds.
- API error bodies are capped at 64 KiB, parsed as Problem Details, and sanitized before being returned in diagnostics.
- Schemas validate URLs, CIDRs, IP addresses, ports, priorities, ASN/hold times, sizes, device names, and absolute storage paths at plan time.

### Import

Resources with parent IDs support `terraform import` using `<parent-id>/<resource-id>` (for example `terraform import latticeve_vm.web <project-id>/<vm-id>`). Templates and offerings accept `<resource-id>` for global resources or `<project-id>/<resource-id>` for project-private resources.

## Development

```sh
make build
make test
make check
make docs
make docs-validate
```

`go test ./...` runs provider schema and registration tests, client unit tests, and CLI integration tests against an in-process mock LatticeVE API using OpenTofu `dev_overrides` when `tofu` is installed.

## Releases

GitHub Actions runs CI on pushes to `main` and pull requests: Go formatting, vet, module verification, OpenTofu example formatting, provider documentation validation, tests, `govulncheck`, and a GoReleaser configuration check.

Pushing a tag matching `v*` (for example `v0.1.0`) runs the release workflow. GoReleaser builds signed 64-bit provider packages for Linux, macOS, Windows, and FreeBSD:

- `terraform-provider-latticeve_<version>_<os>_<arch>.zip`
- `terraform-provider-latticeve_<version>_SHA256SUMS` and its `.sig` signature
- `terraform-provider-latticeve_<version>_manifest.json` Terraform Registry manifest

Publishing requires repository secrets `GPG_PRIVATE_KEY` (ASCII-armored private key) and `PASSPHRASE` (if the key is protected). To publish to the Terraform Registry, add the corresponding public key to the Registry's GPG keys settings and connect the repository.

```sh
git tag v0.1.0
git push origin v0.1.0
```

Pre-release tags such as `v0.1.0-rc.1` are marked as prereleases.

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).
