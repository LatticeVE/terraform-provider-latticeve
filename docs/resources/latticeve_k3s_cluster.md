---
page_title: "latticeve_k3s_cluster Resource"
description: "Manages a LatticeVE managed k3s cluster."
---

# latticeve_k3s_cluster

Manages a managed k3s cluster. Scaling and upgrades are sent to `POST /api/v1/projects/{project_id}/k3s-clusters/{id}/scale`.

## Example Usage

```hcl
resource "latticeve_k3s_cluster" "demo" {
  project_id                = var.project_id
  name                      = "demo"
  network_id                = latticeve_network.app.id
  k3s_version               = "v1.32.3+k3s1"
  template_id               = latticeve_template.ubuntu.id
  control_plane_offering_id = latticeve_vm_offering.small.id
  worker_offering_id        = latticeve_vm_offering.small.id
  control_plane_count       = 1
  worker_count              = 2

  autoscale_enabled      = true
  min_workers            = 1
  max_workers            = 4
  scale_up_cpu_percent   = 80
  scale_down_cpu_percent = 25
  cooldown_seconds       = 300

  auto_upgrade_enabled = true
  upgrade_channel      = "patch"
}
```

## Argument Reference

- `project_id` (Required, ForceNew) Project UUID.
- `name` (Required, ForceNew) Cluster name.
- `network_id` (Required, ForceNew) Project network UUID.
- `storage_pool_id` (Optional, ForceNew) Storage pool UUID.
- `runtime` (Optional, Computed, ForceNew) `libvirt` or `firecracker`; defaults from the template format.
- `cni` (Optional, Computed, ForceNew) `cilium` or `flannel`.
- `k3s_version` (Required) k3s version, for example `v1.32.3+k3s1`. Updating this triggers the scale/upgrade endpoint.
- `template_id` (Required, ForceNew) Node template UUID.
- `control_plane_offering_id` (Required, ForceNew) Control-plane VM offering UUID.
- `worker_offering_id` (Required, ForceNew) Worker VM offering UUID.
- `control_plane_count` (Optional, Computed) `1`, `3`, or `5`.
- `worker_count` (Optional, Computed) Worker count.
- `autoscale_enabled` (Optional, Computed) Enable worker autoscaling.
- `min_workers`, `max_workers`, `scale_up_cpu_percent`, `scale_down_cpu_percent`, `cooldown_seconds` (Optional, Computed) Autoscaling settings.
- `auto_upgrade_enabled` (Optional, Computed) Enable automatic k3s upgrades.
- `upgrade_channel` (Optional, Computed) `stable`, `latest`, or `patch`.
- `ssh_authorized_keys` (Optional, ForceNew) Raw SSH public keys for libvirt nodes. Not supported for Firecracker.
- `ssh_key_ids` (Optional, ForceNew) Project SSH key UUIDs for libvirt nodes. Not supported for Firecracker.

## Attributes Reference

- `id` — Cluster UUID.
- `join_token` (Sensitive) Initial cluster join token returned only at creation.
- `api_endpoint` — Kubernetes API endpoint.
- `kubeconfig_ready` — Whether kubeconfig is available.
- `state` — Cluster state.
- `desired_generation`, `observed_generation` — Reconciliation generations.
- `last_scaled_at`, `last_scale_reason` — Last autoscale details.
- `last_upgraded_at` — Last automatic upgrade timestamp.
- `last_error` — Last reconciliation error.
- `nodes` — Cluster nodes with `id`, `cluster_id`, `project_id`, `role`, `ordinal`, `vm_id`, `port_id`, `node_ip`, `k3s_version`, `state`, `created_at`, and `updated_at`.
- `created_at`, `updated_at` — Timestamps.

## Firecracker SSH

Firecracker microVMs do not use SSH access. When `runtime = "firecracker"`, setting `ssh_authorized_keys` or `ssh_key_ids` fails validation at plan time. If `runtime` is omitted, the controller derives it from the template format, so ensure the selected template is compatible with the SSH configuration.
