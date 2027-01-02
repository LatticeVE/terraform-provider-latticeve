#!/usr/bin/env bash
set -euo pipefail

# Live end-to-end Terraform/OpenTofu runner for LatticeVE scenarios.
# Runs: apply -> plan (0 drift) -> in-place update -> plan (0 drift) -> destroy.
#
# Required env:
#   LATTICEVE_ENDPOINT  e.g. https://192.168.1.190:8443
#   LATTICEVE_API_KEY   personal API key (lve_ak_...)
# Optional env:
#   LATTICEVE_CA_FILE   path to PEM CA certificate bundle
#   TF_BIN              tofu (default) or terraform

SCENARIO="01-smoke-core"
KEEP_ON_FAILURE=0

while [ $# -gt 0 ]; do
  case "$1" in
    --scenario)
      SCENARIO="${2:-}"
      shift 2
      ;;
    --keep-on-failure)
      KEEP_ON_FAILURE=1
      shift
      ;;
    -h|--help)
      sed -n '3,12p' "$0"
      echo "Options: --scenario <name|all>  --keep-on-failure"
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

: "${LATTICEVE_ENDPOINT:?LATTICEVE_ENDPOINT must be set}"
: "${LATTICEVE_API_KEY:?LATTICEVE_API_KEY must be set}"

TF_BIN="${TF_BIN:-$(command -v tofu || command -v terraform || true)}"
if [ -z "$TF_BIN" ]; then
  echo "error: neither tofu nor terraform found in PATH" >&2
  exit 1
fi

CURL_CA_ARGS=()
if [ -n "${LATTICEVE_CA_FILE:-}" ]; then
  CURL_CA_ARGS+=(--cacert "$LATTICEVE_CA_FILE")
  export LATTICEVE_CA_CERT
  LATTICEVE_CA_CERT="$(cat "$LATTICEVE_CA_FILE")"
fi

api_get() {
  local path="$1"
  curl -fsS "${CURL_CA_ARGS[@]}" \
    -H "Authorization: Bearer ${LATTICEVE_API_KEY}" \
    "${LATTICEVE_ENDPOINT%/}${path}"
}

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/latticeve-tf-e2e.XXXXXX")"
BIN_DIR="${TMP_ROOT}/bin"
mkdir -p "$BIN_DIR"

echo "==> Building terraform-provider-latticeve into ${BIN_DIR}"
(cd "$REPO_ROOT" && go build -o "${BIN_DIR}/terraform-provider-latticeve" .)

TFRC="${TMP_ROOT}/dev.tfrc"
cat > "$TFRC" <<EOF
provider_installation {
  dev_overrides {
    "registry.opentofu.org/latticeve/latticeve" = "${BIN_DIR}"
    "latticeve/latticeve" = "${BIN_DIR}"
  }
  direct {}
}
EOF
export TF_CLI_CONFIG_FILE="$TFRC"

echo "==> Discovering live environment IDs from ${LATTICEVE_ENDPOINT}"
PROJECT_ID="$(api_get "/api/v1/projects" | jq -r '[.projects[] | select(.state=="enabled")][0].id // empty')"
ZONE_ID="$(api_get "/api/v1/zones" | jq -r '[.zones[] | select(.state=="enabled")][0].id // empty')"
OFFERING_ID="$(api_get "/api/v1/instance-types" | jq -r '([.instance_types[] | select(.name=="small")][0] // .instance_types[0]).id // empty')"
TEMPLATE_ID="$(api_get "/api/v1/templates" | jq -r '([.templates[] | select(.state=="ready" and .format=="raw" and .architecture=="amd64" and (.name | startswith("alpine")))][0] // [.templates[] | select(.state=="ready" and .format=="raw" and .architecture=="amd64")][0]).id // empty')"
STORAGE_POOL_ID="$(api_get "/api/v1/zones/${ZONE_ID}/storage-pools" | jq -r '[.storage_pools[] | select(.state=="enabled")][0].id // empty')"
ACTOR_ISSUER="$(api_get "/auth/me" | jq -r '.principal.issuer // .issuer // "urn:latticeve:local"' 2>/dev/null || echo "urn:latticeve:local")"
[ -n "$ACTOR_ISSUER" ] || ACTOR_ISSUER="urn:latticeve:local"

for pair in "PROJECT_ID:$PROJECT_ID" "ZONE_ID:$ZONE_ID" "OFFERING_ID:$OFFERING_ID" "TEMPLATE_ID:$TEMPLATE_ID" "STORAGE_POOL_ID:$STORAGE_POOL_ID"; do
  name="${pair%%:*}"
  val="${pair#*:}"
  if [ -z "$val" ]; then
    echo "error: failed to auto-discover ${name}" >&2
    exit 1
  fi
done

echo "    project=${PROJECT_ID} zone=${ZONE_ID} offering=${OFFERING_ID} template=${TEMPLATE_ID} pool=${STORAGE_POOL_ID}"

ACTIVE_WORKDIR=""
cleanup_tmp() {
  local rc=$?
  if [ -n "$ACTIVE_WORKDIR" ] && [ -f "${ACTIVE_WORKDIR}/terraform.tfstate" ]; then
    if [ "$KEEP_ON_FAILURE" -eq 1 ] && [ "$rc" -ne 0 ]; then
      echo "==> Keeping failed workspace at ${ACTIVE_WORKDIR} (--keep-on-failure)" >&2
      return "$rc"
    fi
    echo "==> Trap cleanup: destroying resources in ${ACTIVE_WORKDIR}"
    (cd "$ACTIVE_WORKDIR" && "$TF_BIN" destroy -auto-approve -no-color) || true
  fi
  rm -rf "$TMP_ROOT"
  return "$rc"
}
trap cleanup_tmp EXIT

write_base_tfvars() {
  local target_file="$1"
  local scen="$2"
  local suffix="$3"
  cat > "$target_file" <<EOF
project_id      = "${PROJECT_ID}"
zone_id         = "${ZONE_ID}"
name_prefix     = "tf-e2e-${suffix}"
EOF
  case "$scen" in
    01-smoke-core)
      cat >> "$target_file" <<EOF
offering_id             = "${OFFERING_ID}"
template_id             = "${TEMPLATE_ID}"
storage_pool_id         = "${STORAGE_POOL_ID}"
vpc_name                = "tf-e2e-${suffix}-vpc"
volume_size_bytes       = 1073741824
policy_interval_minutes = 60
policy_retention_count  = 2
webhook_min_severity    = "warning"
webhook_clear_secret    = false
EOF
      ;;
    04-ha-placement-autoscale)
      cat >> "$target_file" <<EOF
offering_id           = "${OFFERING_ID}"
template_id           = "${TEMPLATE_ID}"
storage_pool_id       = "${STORAGE_POOL_ID}"
replica_count         = 2
group_description     = "HA placement replicas"
autoscale_max_members = 4
EOF
      ;;
    05-k3s-multi-pool)
      local k3s_tpl_json k3s_tpl_id k3s_ver k3s_net_id ext_prov_net_id k3s_offering_id
      k3s_offering_id="$(api_get "/api/v1/instance-types" | jq -r '([.instance_types[] | select(.cpus >= 2 and .memory_bytes >= 2147483648)] | sort_by(.memory_bytes, .cpus, .root_disk_bytes))[0].id // empty')"
      [ -n "$k3s_offering_id" ] || k3s_offering_id="$OFFERING_ID"
      k3s_tpl_json="$(api_get "/api/v1/templates" | jq -r '[.templates[] | select(.state=="ready" and .format=="firecracker_ext4" and .architecture=="amd64" and (.k3s_version // "") != "")][0] // empty')"
      k3s_tpl_id="$(echo "$k3s_tpl_json" | jq -r '.id // empty')"
      k3s_ver="$(echo "$k3s_tpl_json" | jq -r '.k3s_version // empty')"
      if [ -z "$k3s_tpl_id" ] || [ -z "$k3s_ver" ]; then
        echo "error: no ready firecracker_ext4 amd64 K3s template with k3s_version found" >&2
        exit 1
      fi
      k3s_net_id="$(api_get "/api/v1/projects/${PROJECT_ID}/networks" | jq -r '[.networks[] | select(.state=="ready" and .topology=="l2" and (.provider_network_id // "") != "")][0].id // empty')"
      ext_prov_net_id=""
      if [ -z "$k3s_net_id" ]; then
        ext_prov_net_id="$(api_get "/api/v1/zones/${ZONE_ID}/provider-networks" | jq -r '[.provider_networks[] | select(.state=="enabled")][0].id // empty')"
      fi
      cat >> "$target_file" <<EOF
offering_id                  = "${k3s_offering_id}"
worker_offering_id           = "${k3s_offering_id}"
template_id                  = "${k3s_tpl_id}"
k3s_version                  = "${k3s_ver}"
storage_pool_id              = "${STORAGE_POOL_ID}"
runtime                      = "firecracker"
network_id                   = "${k3s_net_id}"
external_provider_network_id = "${ext_prov_net_id}"
cluster_autoscale_enabled    = false
pool_autoscale_enabled       = false
EOF
      ;;
    02-compute-day2)
      cat >> "$target_file" <<EOF
offering_id     = "${OFFERING_ID}"
template_id     = "${TEMPLATE_ID}"
storage_pool_id = "${STORAGE_POOL_ID}"
EOF
      ;;
    03-networking-advanced)
      ;;
    06-backup-dr)
      cat >> "$target_file" <<EOF
storage_pool_id = "${STORAGE_POOL_ID}"
EOF
      ;;
    08-identity-access-ops)
      cat > "$target_file" <<EOF
name_prefix   = "tf-e2e-${suffix}"
member_issuer = "${ACTOR_ISSUER}"
EOF
      ;;
    *)
      echo "error: unsupported live scenario '${scen}'" >&2
      exit 2
      ;;
  esac
}

run_update_phase() {
  local workdir="$1"
  local scen="$2"
  local suffix="$3"
  case "$scen" in
    01-smoke-core)
      cat > "${workdir}/terraform.tfvars" <<EOF
project_id              = "${PROJECT_ID}"
zone_id                 = "${ZONE_ID}"
offering_id             = "${OFFERING_ID}"
template_id             = "${TEMPLATE_ID}"
storage_pool_id         = "${STORAGE_POOL_ID}"
name_prefix             = "tf-e2e-${suffix}"
vpc_name                = "tf-e2e-${suffix}-vpc-updated"
volume_size_bytes       = 2147483648
policy_interval_minutes = 120
policy_retention_count  = 3
webhook_min_severity    = "critical"
webhook_clear_secret    = true
EOF
      ;;
    04-ha-placement-autoscale)
      cat > "${workdir}/terraform.tfvars" <<EOF
project_id            = "${PROJECT_ID}"
zone_id               = "${ZONE_ID}"
offering_id           = "${OFFERING_ID}"
template_id           = "${TEMPLATE_ID}"
storage_pool_id       = "${STORAGE_POOL_ID}"
name_prefix           = "tf-e2e-${suffix}"
replica_count         = 2
group_description     = "HA placement replicas (updated)"
autoscale_max_members = 5
EOF
      ;;
    *)
      return 1
      ;;
  esac
}

verify_scenario_live() {
  local workdir="$1"
  local scen="$2"
  if [ "$scen" != "05-k3s-multi-pool" ]; then
    return 0
  fi
  local cluster_id
  cluster_id="$(cd "$workdir" && "$TF_BIN" output -raw cluster_id)"
  echo "==> [${scen}] Waiting for cluster ${cluster_id} and compute node pool to become ready"
  local deadline=$(( $(date +%s) + 480 ))
  local cl_json state kc_ready total_nodes ready_nodes
  while [ "$(date +%s)" -lt "$deadline" ]; do
    cl_json="$(api_get "/api/v1/projects/${PROJECT_ID}/k3s-clusters/${cluster_id}")"
    state="$(echo "$cl_json" | jq -r '.cluster.state // ""')"
    kc_ready="$(echo "$cl_json" | jq -r '.cluster.kubeconfig_ready // false')"
    total_nodes="$(echo "$cl_json" | jq -r '[.nodes[] | select(.state != "deleted")] | length')"
    ready_nodes="$(echo "$cl_json" | jq -r '[.nodes[] | select(.state == "ready" and .health_state == "ready")] | length')"
    echo "    state=${state} kubeconfig_ready=${kc_ready} nodes=${ready_nodes}/${total_nodes}"
    if [ "$state" = "ready" ] && [ "$kc_ready" = "true" ] && [ "$total_nodes" -eq 3 ] && [ "$ready_nodes" -eq 3 ]; then
      break
    fi
    if [ "$state" = "error" ]; then
      echo "error: cluster entered error state: $(echo "$cl_json" | jq -c '.cluster.last_error')" >&2
      return 1
    fi
    sleep 10
  done
  if [ "$state" != "ready" ] || [ "$kc_ready" != "true" ] || [ "$ready_nodes" -ne 3 ]; then
    echo "error: cluster ${cluster_id} did not reach 3/3 ready within timeout" >&2
    return 1
  fi
  echo "==> [${scen}] Verifying live Kubernetes nodes, label workload=batch, and taint dedicated=batch:NoSchedule"
  local live_deadline=$(( $(date +%s) + 90 ))
  local ln_json live_ready
  while [ "$(date +%s)" -lt "$live_deadline" ]; do
    ln_json="$(api_get "/api/v1/projects/${PROJECT_ID}/k3s-clusters/${cluster_id}/live-nodes?refresh=true")"
    live_ready="$(echo "$ln_json" | jq -r '[.nodes[] | select(.ready == true)] | length')"
    if [ "$live_ready" -eq 3 ]; then
      echo "    live_nodes=${live_ready}/3 ready"
      break
    fi
    sleep 5
  done
  if [ "$live_ready" -ne 3 ]; then
    echo "error: live nodes did not reach 3/3 ready (live_ready=${live_ready})" >&2
    echo "$ln_json" | jq -c '[.nodes[] | {name, ready, unschedulable}]' >&2
    return 1
  fi
  if command -v kubectl >/dev/null 2>&1; then
    local kc_file="${workdir}/kubeconfig"
    api_get "/api/v1/projects/${PROJECT_ID}/k3s-clusters/${cluster_id}/kubeconfig" > "$kc_file"
    chmod 600 "$kc_file"
    local k_json k_ready has_pool_node
    k_json="$(kubectl --kubeconfig "$kc_file" get nodes -o json)" || { rm -f "$kc_file"; return 1; }
    rm -f "$kc_file"
    k_ready="$(echo "$k_json" | jq -r '[.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True"))] | length')"
    has_pool_node="$(echo "$k_json" | jq -r '[.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True") and (.metadata.labels["workload"] == "batch") and (.metadata.labels["latticeve.io/node-pool"] == "compute") and any(.spec.taints[]?; .key == "dedicated" and .value == "batch" and .effect == "NoSchedule"))] | length')"
    if [ "$k_ready" -ne 3 ] || [ "$has_pool_node" -lt 1 ]; then
      echo "error: kubectl node check failed (ready=${k_ready}/3, has_pool_node=${has_pool_node})" >&2
      echo "$k_json" | jq -c '[.items[] | {name: .metadata.name, labels: .metadata.labels, taints: .spec.taints}]' >&2
      return 1
    fi
    echo "    kubectl verified ${k_ready}/3 Ready and compute pool label/taint (${has_pool_node} node)"
  else
    echo "    warning: kubectl not found; skipped label/taint verification" >&2
  fi
  echo "==> [${scen}] Refreshing async computed outputs into state"
  (cd "$workdir" && "$TF_BIN" apply -refresh-only -auto-approve -no-color)
  return 0
}

run_scenario() {
  local scen="$1"
  local src="${REPO_ROOT}/examples/scenarios/${scen}"
  if [ ! -d "$src" ]; then
    echo "error: scenario directory not found: ${src}" >&2
    exit 1
  fi
  local suffix
  suffix="$(date +%s)-${RANDOM}"
  local workdir="${TMP_ROOT}/${scen}"
  mkdir -p "$workdir"
  cp "$src"/*.tf "$workdir/"
  ACTIVE_WORKDIR="$workdir"

  write_base_tfvars "${workdir}/terraform.tfvars" "$scen" "$suffix"

  echo "==> [${scen}] Phase 1: apply"
  (cd "$workdir" && "$TF_BIN" apply -auto-approve -no-color)

  verify_scenario_live "$workdir" "$scen"

  echo "==> [${scen}] Drift check 1"
  (cd "$workdir" && "$TF_BIN" plan -detailed-exitcode -no-color)

  if run_update_phase "$workdir" "$scen" "$suffix"; then
    echo "==> [${scen}] Phase 2: in-place update"
    (cd "$workdir" && "$TF_BIN" apply -auto-approve -no-color)

    echo "==> [${scen}] Drift check 2"
    (cd "$workdir" && "$TF_BIN" plan -detailed-exitcode -no-color)
  fi

  echo "==> [${scen}] Phase 3: destroy"
  (cd "$workdir" && "$TF_BIN" destroy -auto-approve -no-color)
  ACTIVE_WORKDIR=""
  echo "==> [${scen}] PASS"
}

if [ "$SCENARIO" = "all" ]; then
  run_scenario "01-smoke-core"
  run_scenario "04-ha-placement-autoscale"
else
  run_scenario "$SCENARIO"
fi

echo "==> All requested live E2E scenarios passed."
