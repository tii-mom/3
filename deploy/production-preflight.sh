#!/usr/bin/env bash

set -Eeuo pipefail
umask 077

DEPLOY_DIR=${DEPLOY_DIR:-/opt/sub2api-deploy}
ENV_FILE=${ENV_FILE:-$DEPLOY_DIR/.env}
BACKUP_DIR=${BACKUP_DIR:-$DEPLOY_DIR/backups/preflight}
IMAGE_REPOSITORY=${IMAGE_REPOSITORY:-ghcr.io/tii-mom/3}
IMAGE_DIGEST=${1:-}
CONFIRMATION=${2:-}
PROD_POSTGRES_CONTAINER=${PROD_POSTGRES_CONTAINER:-sub2api-postgres}
PROD_APP_CONTAINER=${PROD_APP_CONTAINER:-sub2api}
RESTORE_IMAGE=${RESTORE_IMAGE:-postgres:18-alpine}
RESTORE_TIMEOUT=${RESTORE_TIMEOUT:-120}

file_mode() {
  stat -c '%a' "$1" 2>/dev/null || stat -f '%Lp' "$1"
}

available_bytes_for() {
  if df --output=avail -B1 "$1" >/dev/null 2>&1; then
    df --output=avail -B1 "$1" | tail -1 | tr -d ' '
  else
    df -Pk "$1" | awk 'NR == 2 { print $4 * 1024 }'
  fi
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

if [[ ! "$IMAGE_DIGEST" =~ ^sha256:[0-9a-f]{64}$ ]]; then
  printf 'Usage: %s <sha256:image-digest> BACKUP_AND_RESTORE_ONLY\n' "$0" >&2
  exit 2
fi
if [[ "$CONFIRMATION" != "BACKUP_AND_RESTORE_ONLY" ]]; then
  printf 'Refusing preflight without exact BACKUP_AND_RESTORE_ONLY confirmation.\n' >&2
  exit 2
fi
if [[ ! -f "$ENV_FILE" || -L "$ENV_FILE" ]]; then
  printf 'Refusing preflight: %s must be a regular, non-symlink file.\n' "$ENV_FILE" >&2
  exit 1
fi

env_mode=$(file_mode "$ENV_FILE")
if (( (8#$env_mode & 8#077) != 0 )); then
  printf 'Refusing preflight: %s permissions are %s; require 600 or stricter.\n' "$ENV_FILE" "$env_mode" >&2
  exit 1
fi

set -a
# shellcheck disable=SC1090
source "$ENV_FILE"
set +a

POSTGRES_USER=${POSTGRES_USER:-sub2api}
POSTGRES_DB=${POSTGRES_DB:-sub2api}
TARGET_IMAGE="$IMAGE_REPOSITORY@$IMAGE_DIGEST"
run_id="$(date -u +%Y%m%dT%H%M%SZ)-$$"
backup_path="$BACKUP_DIR/sub2api-$run_id.dump"
report_path="$BACKUP_DIR/sub2api-$run_id-financialgate.json"
restore_container="sub2api-preflight-postgres-$run_id"
restore_network="sub2api-preflight-$run_id"
restore_password=$(openssl rand -hex 24)

# Retention is a separate, approved maintenance operation.
cleanup() {
  # 必须带 -v：restore 容器未显式声明卷，Docker 会给它建匿名卷并把整库
  # pg_restore 进去（约 1.5~2GB）。只删容器不删卷的话，每次 preflight 都会
  # 在 /var/lib/docker/volumes 下留一份孤儿数据；实测累计到 40 个卷、
  # 32GB，把 50G 系统盘推到 90%，进而卡住后续部署的磁盘预检。
  docker rm -fv "$restore_container" >/dev/null 2>&1 || true
  docker network rm "$restore_network" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

for container in "$PROD_APP_CONTAINER" "$PROD_POSTGRES_CONTAINER"; do
  state=$(docker inspect "$container" --format '{{.State.Status}}' 2>/dev/null || true)
  if [[ "$state" != "running" ]]; then
    printf 'Refusing preflight: production container %s is %s.\n' "$container" "${state:-missing}" >&2
    exit 1
  fi
done

server_version=$(docker exec "$PROD_POSTGRES_CONTAINER" \
  psql -XAt -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c 'SHOW server_version')
server_major=${server_version%%.*}
if [[ "$server_major" != "18" ]]; then
  printf 'Refusing preflight: expected PostgreSQL 18, found %s.\n' "$server_version" >&2
  exit 1
fi

db_bytes=$(docker exec "$PROD_POSTGRES_CONTAINER" \
  psql -XAt -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT pg_database_size(current_database())")
user_count=$(docker exec "$PROD_POSTGRES_CONTAINER" \
  psql -XAt -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT CASE WHEN to_regclass('users') IS NULL THEN 0 ELSE (SELECT COUNT(*) FROM users) END")
migration_count=$(docker exec "$PROD_POSTGRES_CONTAINER" \
  psql -XAt -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  -c "SELECT CASE WHEN to_regclass('schema_migrations') IS NULL THEN 0 ELSE (SELECT COUNT(*) FROM schema_migrations) END")
available_bytes=$(available_bytes_for "$DEPLOY_DIR")
required_bytes=$((db_bytes * 3 + 1073741824))
if (( available_bytes < required_bytes )); then
  printf 'Refusing preflight: insufficient disk (available=%s required=%s).\n' "$available_bytes" "$required_bytes" >&2
  exit 1
fi

mkdir -p "$BACKUP_DIR"
docker exec "$PROD_POSTGRES_CONTAINER" \
  pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  --lock-wait-timeout=3s --format=custom --compress=6 --no-owner --no-acl > "$backup_path"
if [[ ! -s "$backup_path" ]]; then
  printf 'Logical backup is empty: %s\n' "$backup_path" >&2
  exit 1
fi
backup_sha256=$(sha256_file "$backup_path")
printf 'Backup created before candidate validation: %s\n' "$backup_path"
printf 'Backup SHA-256: %s\n' "$backup_sha256"
docker pull "$TARGET_IMAGE" >/dev/null
docker pull "$RESTORE_IMAGE" >/dev/null
docker network create --internal "$restore_network" >/dev/null
docker run -d --name "$restore_container" --network "$restore_network" \
  --label sub2api.preflight=true \
  -e POSTGRES_USER=preflight \
  -e POSTGRES_PASSWORD="$restore_password" \
  -e POSTGRES_DB=sub2api_restore \
  "$RESTORE_IMAGE" >/dev/null

deadline=$((SECONDS + RESTORE_TIMEOUT))
until docker exec "$restore_container" pg_isready -U preflight -d sub2api_restore >/dev/null 2>&1; do
  if (( SECONDS >= deadline )); then
    printf 'Timed out waiting for isolated restore database.\n' >&2
    exit 1
  fi
  sleep 2
done

docker exec -i "$restore_container" pg_restore \
  -U preflight -d sub2api_restore --exit-on-error --single-transaction \
  --no-owner --no-acl < "$backup_path"

restored_user_count=$(docker exec "$restore_container" \
  psql -XAt -U preflight -d sub2api_restore -c 'SELECT COUNT(*) FROM users')
restored_migration_count=$(docker exec "$restore_container" \
  psql -XAt -U preflight -d sub2api_restore -c 'SELECT COUNT(*) FROM schema_migrations')
if [[ "$restored_user_count" != "$user_count" || "$restored_migration_count" != "$migration_count" ]]; then
  printf 'Restore count mismatch: users %s/%s, migrations %s/%s.\n' \
    "$restored_user_count" "$user_count" "$restored_migration_count" "$migration_count" >&2
  exit 1
fi

if ! docker run --rm --network "$restore_network" --entrypoint /app/financialgate \
  -e FINANCIAL_GATE_ALLOW_NON_LOCAL=true \
  "$TARGET_IMAGE" \
  -database-url "postgres://preflight:$restore_password@$restore_container:5432/sub2api_restore?sslmode=disable" \
  -timeout 10m > "$report_path"; then
  printf 'Financial gate failed against the isolated restore. Production was not modified.\n' >&2
  printf 'Backup retained at %s (SHA-256: %s).\n' "$backup_path" "$backup_sha256" >&2
  exit 1
fi

# Pin the exact contract independently of the image under test.
# The entire script runs on stdin over SSH, so keep the contract inline.
if ! jq -se '
  [
    "credit_bucket_balance_mismatch",
    "duplicate_distribution_commission",
    "invalid_distribution_relation",
    "migration_audit_unreconciled",
    "negative_distribution_wallet",
    "negative_partner_wallet",
    "negative_wholesale_wallet",
    "open_reconciliation_issues",
    "partially_deducted_commission_base_mismatch",
    "reversed_recharge_without_single_reversal",
    "shop_order_deduction_identity",
    "unrefunded_shop_wallet_deduction",
    "voucher_without_ledger"
] as $metrics |
  {
    "175_disable_refunds_platform_wide.sql": "67ac25f240a4a222de4e8aba87a71c13a16dd63e816ebac024328735c1acf428",
    "176_credit_accounts_and_vouchers.sql": "082759dec1ce5cae4661602663514f86fdcfc7a6975cb75e6f3c5f6ad177561f",
    "177_distribution_program.sql": "9b5febfd91c843bcae5d034fa5cacb10518c858de2b51644bb3670320d48c24b",
    "178_saas_control_plane.sql": "9168db6f624858324788fd906fe409c6760c5a03d4a8eedf6c00855a98aa5f1b",
    "179_financial_runtime_controls.sql": "07559630708086ee4b39db5c7da7d6034724c343dfc4223cc1299d885627d870",
    "180_distribution_reversals.sql": "f1885f5317db7e5d12b529fd84820df4b6137952d48bee32b8c1d6d4381e07f2",
    "188_compute_company_t0.sql": "284157b891a6503f80e0cbb7fcceb38687330c544564a32a958a912e326ccb77",
    "189_distribution_conversion_idempotency_scope.sql": "163a4d49ab98fe609bf0818ac23a90148e33e0ab0582a31e61b321044bf39202",
    "190_distribution_purchase_multiplier.sql": "f7c7bd0c4416d6a3ae570914976b57faa2e070e12c1905419c0bdd0670ea07f4",
    "191_reconcile_legacy_credit_balances.sql": "2e77afc5fa8b33d3f0d26ec9ed3ac3f19b21aae993ceb2e2353c6e6ca12344e3",
    "194_resolve_stale_reconciliation_issues.sql": "5152cbd3622b0afb032944421981f43c9a307a781fee7c8191907c872a3caf80",
    "195_resolve_currently_balanced_reconciliation_issues.sql": "2c1fc010411a97fbb5b3ba203b580928dd910a48ce8f115e1171193292c86eea",
    "196_resolve_post_rollout_balanced_reconciliation_issues.sql": "c2413a7bf2dd61e1962703e9c07375a0e581400d21e67db7313ec6ac251aa740",
    "197_resolve_balanced_reconciliation_issues.sql": "704a4a02897d3f0f2a75b5d8047407df9e3ec581c9955748d0c2e90d2effa596",
    "205_balance_voucher_idempotency.sql": "189869889beca89dac8db5474e32798f8291fe33e10b20b0ecde610708673bdd",
    "211_promotion_single_level.sql": "5e8fcbbd4c5dda225ceacff2a3cf6ee99d47a6ecec2792a71d61dbcbb6513c9d",
    "212_promotion_drop_tiers.sql": "4e8ffb550452686689f33fbd3482c3251e5dd48d30fd288995db90482217cc43",
    "213_shop_wallet_deduction.sql": "630b138fb3be3acf9c9f175281bb550f578cb890a16889e82aab69201335c9ae",
    "217_a9_wallet_token_payment.sql": "8b40a7f2c69c3c43ea44f9671266512453630bc96fa2d3af31b63fe24fe22bc9",
    "218_a9_strict_finality_evidence.sql": "d23749a2984d220d882981b560cac51a2ca53536c989fdb2f8e293ebf2e1fce1",
    "219_a9_universal_payment_invoices.sql": "5d3b4586a9f48be70e16efcb56916389bd034c19e8b1ff7755289899a0e67728",
    "220_a9_once_and_reconcile.sql": "fa8f4c8ab5ab4db68e5d01509fddb6b9a4ade3475fb88b107743fd771c4655db",
    "221_a9_invoice_quote.sql": "5f3606a36a2f59abb97b7765bf795c31a0076d457621093a20367c397f70f041"
} as $checksums |
  length == 1 and (.[0] |
    (.migrations_after_first | type == "number" and floor == . and . >= ($checksums | length)) and
    (.migrations_after_first == .migrations_after_second) and
    (.required_migrations == ($checksums | keys)) and
    (.verified_migration_checksums == $checksums) and
    (.reconciliation | type == "object" and keys == $metrics and all(.[]; type == "number" and . == 0))
  )
' "$report_path" >/dev/null; then
  printf 'Financial reconciliation failed; report retained at %s.\n' "$report_path" >&2
  exit 1
fi

printf 'Production source was not migrated or modified.\n'
printf 'Candidate image: %s\n' "$TARGET_IMAGE"
printf 'PostgreSQL: %s; users: %s; migrations before restore gate: %s\n' \
  "$server_version" "$user_count" "$migration_count"
printf 'Backup: %s\n' "$backup_path"
printf 'Backup SHA-256: %s\n' "$backup_sha256"
printf 'Financial gate report: %s\n' "$report_path"
