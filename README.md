# terraform-provider-latticeve

Terraform provider for the LatticeVE `/api/v1` control plane.

The provider uses bearer API-key authentication (`Authorization: Bearer lve_ak_...`) and targets the current LatticeVE HTTP API. It is built with `terraform-plugin-sdk/v2`.

## Requirements

- Go 1.27.5+
- Terraform 1.11+ or OpenTofu 1.11+ (required for write-only secret attributes)
- A 64-bit platform for the provider binary
- A reachable LatticeVE controller
- A LatticeVE API key (`lve_ak_...`) or OAuth2 bearer token

## Build and local development

```sh
go build -o terraform-provider-latticeve .
go test ./...
```

To use a locally built provider with Terraform/OpenTofu, point a `dev_overrides` block at the directory containing `terraform-provider-latticeve`:

```hcl
# terraform.rc or ~/.terraformrc
provider_installation {
  dev_overrides {
    "latticeve/latticeve" = "/absolute/path/to/provider-dir"
  }
  direct {}
}
```

Set `TF_CLI_CONFIG_FILE=/absolute/path/to/terraform.rc`, use `source = "latticeve/latticeve"` in `required_providers`, and run `terraform apply` (with dev overrides you can skip `terraform init`).

## Provider configuration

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
  api_key  = "lve_ak_..."
  ca_cert  = file("${path.module}/controller-ca.pem")
}
```

| Argument | Environment variable | Default | Description |
| --- | --- | --- | --- |
| `endpoint` | `LATTICEVE_ENDPOINT` | `http://127.0.0.1:8080` | LatticeVE controller base URL. Plaintext HTTP is only allowed for loopback hosts unless `allow_insecure_http` is set. |
| `api_key` | `LATTICEVE_API_KEY` | none (required) | API key or bearer token. Prefer the environment variable over configuration files. |
| `insecure` | `LATTICEVE_INSECURE` | `false` | Skip TLS certificate verification. Emits a warning; prefer `ca_cert`. |
| `ca_cert` | `LATTICEVE_CA_CERT` | none | PEM-encoded CA certificate bundle for verifying the controller TLS certificate. |
| `allow_insecure_http` | `LATTICEVE_ALLOW_INSECURE_HTTP` | `false` | Allow plaintext HTTP to non-loopback controllers. Sends the API key in cleartext and emits a warning. |

The provider rejects non-loopback `http://` endpoints by default and never follows HTTP redirects, so bearer credentials are not forwarded or downgraded. Endpoints containing userinfo, query strings, or fragments are rejected.

Write-only attributes (`latticeve_storage_pool.backend_config.ceph_secret`, `latticeve_smtp_settings.password`, and `latticeve_oidc_provider.client_secret`) are not stored in Terraform plan or state and require Terraform/OpenTofu 1.11+. Computed one-time secrets (`latticeve_ssh_key.private_key_pem`, `latticeve_api_key.secret`, `latticeve_host.enrollment_token`, and `latticeve_k3s_cluster.join_token`) and ForceNew sensitive inputs (`latticeve_vm.cloud_init_user_data` and `latticeve_vpn_tunnel.pre_shared_key`) are stored in Terraform state; use encrypted remote state and restrict access to it.

## Resources

### Create-only resources

The current LatticeVE API does not expose DELETE endpoints for these resources. Terraform `destroy` removes them from state and emits a warning; it does not remove them from the controller.

- `latticeve_account`
- `latticeve_project`
- `latticeve_zone`
- `latticeve_host`
- `latticeve_storage_pool`
- `latticeve_provider_network` (state can be updated through the `/state` endpoint)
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

### Notable resource behavior

- `latticeve_vm` sends an `Idempotency-Key` on create and deletes through `POST /api/v1/projects/{project_id}/vms/{id}/actions` with `{"action":"delete"}`.
- `latticeve_k3s_cluster` scales and upgrades through `POST /api/v1/projects/{project_id}/k3s-clusters/{id}/scale`. The provider supports the API's `auto_upgrade_enabled`, `upgrade_channel` (`stable`, `latest`, or `patch`), and computed `last_upgraded_at` fields.
- Firecracker k3s clusters do not expose SSH access in the LatticeVE UI. The provider rejects `ssh_authorized_keys` and `ssh_key_ids` when `runtime = "firecracker"`. If `runtime` is omitted, the API derives the runtime from the template format; SSH keys remain available for libvirt clusters.
- `latticeve_provider_network` starts disabled on creation. Set `state = "enabled"` to activate it; updates call the `/state` endpoint.
- `latticeve_storage_pool` accepts a single `backend_config` block, including write-only `ceph_secret` for Ceph pools. `backend_config` is sent as an object to the API and exposed as a one-element block in Terraform; the API never returns `ceph_secret`, so reads preserve it through write-only semantics instead of replacing the pool.
- `latticeve_template` accepts either an optional `image_file` streamed during creation or an asynchronous `source_url` (with optional `source_sha256`). `source_url` accepts public HTTPS URLs, including presigned object-store URLs; the controller rejects private/link-local/metadata targets and verifies checksum, size, and quota limits. The provider waits for URL imports to reach `ready` or `error` (setting computed `import_error`). `image_file` must resolve to a regular non-empty file inside the provider working directory and at most 32 GiB; symlinks escaping that directory, devices, FIFOs, and directories are rejected.
- `latticeve_smtp_settings` manages the cluster-wide SMTP and notification singleton through `GET`/`PUT /api/v1/cluster/smtp` and requires a system-admin API key. `password` is sensitive and write-only; omit it to preserve the stored password, or set `clear_password = true` to clear it. The API has no DELETE endpoint, so destroy removes the resource from state and leaves the controller settings unchanged.
- `latticeve_volume` supports resize, attach, and detach, including asynchronous online KVM operations, and accepts `source_snapshot_id` to clone a ready volume snapshot (zone/storage pool default from the snapshot; size defaults from the snapshot and may grow). The provider waits for transitional volume states (`creating`, `attaching`, `detaching`, `resizing`) to settle. `latticeve_iso` supports attach and detach. `latticeve_floating_ip` supports associate and disassociate.
- `latticeve_volume_snapshot` and `latticeve_vm_snapshot` create host-side snapshots asynchronously and wait for `ready` (or fail with the bounded API `error`). `latticeve_vm_snapshot` captures the root disk and attached data volumes; `include_memory = true` is rejected by the controller, and `quiesce = true` freezes guest filesystems on KVM.
- `latticeve_instance_group` and `latticeve_affinity_group` manage `vm_ids` membership through the membership endpoints.
- `latticeve_autoscale_group` updates min/max/desired members and `state` through the `/scale` endpoint.
- `latticeve_project_member` and `latticeve_account_member` create or replace role assignments through the members endpoint.
- Template URL imports, volume clone/attach/detach/resize transitions, and snapshot create/delete operations are waited on until they reach a terminal state. Other asynchronous VM/network jobs still surface through subsequent reads of the controller state.

### API reliability and validation

- Transient failures (`408`, `429`, `500`, `502`, `503`, `504`, and transient network errors) are retried up to three times with bounded exponential backoff. Retries are limited to idempotent methods (`GET`, `HEAD`, `OPTIONS`, `PUT`, `DELETE`) and `POST`/`PATCH` requests carrying an `Idempotency-Key`; non-idempotent requests and non-seekable streaming uploads are not retried. `Retry-After` is honored up to 30 seconds.
- API error bodies are capped at 64 KiB and parsed as Problem Details. Raw non-JSON error bodies are never echoed, and Problem Details fields are truncated and stripped of control characters before being returned in diagnostics.
- Schemas validate URLs, CIDRs, IP addresses, ports, priorities, ASN/hold-time ranges, sizes, device names, and absolute storage paths at plan time. OIDC endpoints require HTTPS; URLs fetched by the controller reject metadata, link-local, and loopback targets. Plaintext HTTP ISO URLs are accepted with a warning.

### Import

Resources with parent IDs support Terraform import. For project- or zone-scoped resources, use `<parent-id>/<resource-id>` (for example `terraform import latticeve_vm.web <project-id>/<vm-id>`). Templates and offerings accept `<resource-id>` for global resources or `<project-id>/<resource-id>` for project-private resources.

## Data sources

List data sources return `items` and accept optional `id` and `name` filters:

- `latticeve_accounts`
- `latticeve_projects` (optional `account_id` filter)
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

## Examples

See [`examples/basic/main.tf`](examples/basic/main.tf) and [`examples/k3s/main.tf`](examples/k3s/main.tf).

## Testing

`go test ./...` runs:

- provider schema validation and registration tests
- client unit tests with `httptest`
- full CLI integration tests against an in-process mock LatticeVE API using OpenTofu `dev_overrides` when `tofu` is installed (the tests look for `/opt/homebrew/bin/tofu` or `tofu` in `PATH`)

The CLI tests cover apply, clean re-plan, destroy, create-only warnings, data sources, updates, and Firecracker SSH validation.

## Releases

GitHub Actions runs `ci.yml` on pushes to `main` and pull requests: Go formatting, vet, module verification, OpenTofu example formatting, tests, `govulncheck`, and a GoReleaser configuration check. Actions are pinned to immutable commit SHAs and GoReleaser is pinned to an exact version. Dependabot checks Go modules and GitHub Actions weekly.

Pushing a tag matching `v*` (for example `v0.1.0`) runs `release.yml`. A `verify` job runs formatting, vet, module verification, race tests, and `govulncheck` before GoReleaser is allowed to publish. GoReleaser builds signed 64-bit release assets for Linux, macOS, Windows, and FreeBSD, including:

- `terraform-provider-latticeve_<version>_<os>_<arch>.zip` provider packages
- `terraform-provider-latticeve_<version>_SHA256SUMS` and its `.sig` GPG signature
- `terraform-provider-latticeve_<version>_manifest.json` Terraform Registry manifest

The workflow requires repository secrets `GPG_PRIVATE_KEY` (ASCII-armored private key) and `PASSPHRASE` (if the key is protected). To publish to the Terraform Registry, add the corresponding public key to the registry's GPG keys settings and connect the repository.

```sh
git tag v0.1.0
git push origin v0.1.0
```

The release is published automatically; prerelease tags such as `v0.1.0-rc.1` are marked as prereleases.

## Limitations

- Create-only resources listed above cannot be deleted by Terraform until LatticeVE adds delete endpoints.
- VM/network action jobs are not waited on beyond the resource operations listed above; reads observe current controller state.
- Provider schemas are generated directly in Go; Terraform Registry-style documentation is maintained under `docs/`.
