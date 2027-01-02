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
