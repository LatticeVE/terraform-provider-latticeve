# LatticeVE Terraform Scenario Examples

These runnable scenarios cover the full LatticeVE feature surface and double as end-to-end validation suites for both `terraform-provider-latticeve` and the LatticeVE controller/host agents.

Every directory is validated against the compiled provider schema by `go test ./...` (`TestValidateExampleScenarios`), and hardware-independent scenarios can be executed live against any LatticeVE environment using `scripts/test-live-e2e.sh`.

| Scenario | Features Covered | Live Default |
| --- | --- | --- |
| [`01-smoke-core`](./01-smoke-core) | VPC, routed subnet, custom & auto OVN DNS, SSH key, VM, attached volume (grow-only resize), snapshot policy, alert webhook (write-only secret rotation/clear), secondary storage data source | Yes (`all`) |
| [`02-compute-day2`](./02-compute-day2) | UEFI firmware, custom root disk, inline data disks, secondary NIC (`latticeve_vm_nic`), volume/VM snapshots, volume & VM cloning, optional ISO upload/boot | Optional |
| [`03-networking-advanced`](./03-networking-advanced) | Multi-VPC peering, custom VPC routes, security groups & rules, OVN L4 load balancer, VPC DNS, optional floating IP & port forwarding, optional VPN tunnel (write-only PSK) & BGP peer | Optional |
| [`04-ha-placement-autoscale`](./04-ha-placement-autoscale) | Multi-VM replicas, instance groups, host anti-affinity groups, autoscale groups (disabled by default for safe smoke), list data sources | Yes (`all`) |
| [`05-k3s-multi-pool`](./05-k3s-multi-pool) | Managed K3s cluster with auto-heal, auto-upgrade, autoscaling, dedicated worker node pool (labels, taints, per-pool autoscale), cluster & node-pool data sources | Optional (`--scenario 05-k3s-multi-pool`) |
| [`06-backup-dr`](./06-backup-dr) | Off-cluster S3 (and optional NFS) backup targets with write-only secret keys, backup policies, snapshot policies, alert webhooks, backup data sources | Optional |
| [`07-gpu-pci-passthrough`](./07-gpu-pci-passthrough) | Host PCI/GPU discovery, VFIO passthrough enablement, KVM VM attachment, available PCI device data sources | Hardware dependent (IOMMU/VFIO) |
| [`08-identity-access-ops`](./08-identity-access-ops) | Accounts, projects with quotas, account/project RBAC memberships, API keys, optional OIDC provider & SMTP settings (write-only secrets), identity data sources | Optional |

## Quick Validation (Offline)

```bash
tofu fmt -check -recursive examples
go test -v -run TestValidateExampleScenarios ./...
```

## Live Lab End-to-End Smoke

```bash
LATTICEVE_ENDPOINT="https://controller.example.com:8443" \
LATTICEVE_API_KEY="lve_ak_..." \
LATTICEVE_CA_FILE="/path/to/ca.crt" \
./scripts/test-live-e2e.sh --scenario all
```

`scripts/test-live-e2e.sh` auto-discovers an enabled project, zone, instance type, ready `raw` `amd64` template, and enabled storage pool, builds the provider from source into a temporary directory, and executes:

1. `tofu apply -auto-approve`
2. `tofu plan -detailed-exitcode` (asserts zero drift)
3. Scenario-specific in-place update + `tofu plan -detailed-exitcode` (asserts zero drift)
4. `tofu destroy -auto-approve` (also runs in an `EXIT` trap on failure unless `--keep-on-failure` is passed)
