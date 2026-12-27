#!/usr/bin/env bash
# Disposable Linux PR runners only. No published ports, host database,
# deployment configuration, real wallets or remote payment services.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "${GITHUB_EVENT_NAME:-}" == pull_request && "${RUNNER_OS:-}" == Linux ]]
[[ -x "$RUNNER_TEMP/candidate" && -x "$RUNNER_TEMP/baseline" ]]
db=$(docker run -d --rm --network none -e POSTGRES_DB=fixture -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18-trixie)
ids=("$db")
cleanup() {
  local i
  for ((i=${#ids[@]}-1; i>=0; i--)); do
    docker stop -t 3 "${ids[i]}" >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT
ns="container:$db"
cache=$(docker run -d --rm --network "$ns" redis:8.4 redis-server --bind 127.0.0.1 --save '' --appendonly no)
ids+=("$cache")
sql() { docker exec -i "$db" psql -XAtq -v ON_ERROR_STOP=1 -U postgres -d fixture "$@"; }
for i in {1..45}; do
  if docker exec "$db" pg_isready -h 127.0.0.1 -U postgres -d fixture && docker exec "$cache" redis-cli ping | grep -q PONG; then break; fi
  sleep 1
done
export FIXTURE_PASSWORD ADMIN_PASSWORD JWT_SECRET TOTP_ENCRYPTION_KEY
FIXTURE_PASSWORD=$(openssl rand -hex 18)
ADMIN_PASSWORD=$(openssl rand -hex 18)
JWT_SECRET=$(openssl rand -hex 32)
TOTP_ENCRYPTION_KEY=$(openssl rand -hex 32)
launch() {
  local binary=$1 enabled=$2 port=$3
  instance=$(docker run -d --rm --network "$ns" --user 65534:65534 --workdir /tmp \
    -e ADMIN_EMAIL=operator@example.invalid -e ADMIN_PASSWORD -e FIXTURE_PASSWORD -e JWT_SECRET -e TOTP_ENCRYPTION_KEY \
    -e SERVER_PORT="$port" -e SERVER_HOST=127.0.0.1 -e AUTO_SETUP=true -e DATA_DIR=/tmp \
    -e DATABASE_HOST=127.0.0.1 -e DATABASE_DBNAME=fixture -e DATABASE_USER=postgres -e DATABASE_PASSWORD=fixture \
    -e REDIS_HOST=127.0.0.1 -e A9_UNIFIED_CHECKOUT_ENABLED="$enabled" -e A9_PAYMENT_ENABLED=true \
    -e A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS="${fixture_id:-}" \
    -e A9_DAPP_ORIGIN=https://fixture.invalid -e A9_TONCENTER_API_URL=http://127.0.0.1:1/v3 \
    -e A9_TONCENTER_V2_API_URL=http://127.0.0.1:1/v2 \
    -e A9_MERCHANT_WALLET="0:$(printf 'a%.0s' {1..64})" -e A9_JETTON_MASTER_ADDRESS="0:$(printf 'b%.0s' {1..64})" \
    -v "$RUNNER_TEMP/$binary:/server:ro" -v "$PWD/backend/resources:/tmp/resources:ro" \
    --entrypoint /server python:3.13-slim-trixie)
  ids+=("$instance")
  for i in {1..90}; do
    if [[ "$(docker inspect -f '{{.State.Running}}' "$instance")" != true ]]; then
      echo "Fixture server exited before readiness ($binary)"
      return 1
    fi
    if docker exec "$instance" python -c 'import os,urllib.request; urllib.request.urlopen("http://127.0.0.1:"+os.environ["SERVER_PORT"]+"/health/ready",timeout=2)' 2>/dev/null; then return 0; fi
    sleep 1
  done
  return 1
}
probe() {
  docker exec -i "$instance" python - "$1" <<'PY'
import json, os, sys, urllib.request, urllib.error

phase = sys.argv[1]
url = 'http://127.0.0.1:' + os.environ['SERVER_PORT'] + '/api/v1/'
headers = {'Content-Type':'application/json'}


def request(path, data=None, reject=None):
    body = json.dumps(data).encode() if data is not None else None
    req = urllib.request.Request(url + path, data=body, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=8) as response:
            if path == 'payment/checkout-info':
                policy = response.headers.get('Cache-Control', '')
                assert 'private' in policy and 'no-store' in policy
            result = json.load(response)
        assert not reject, (phase, path, 'unexpected success')
        return result.get('data', result)
    except urllib.error.HTTPError as ex:
        reason = json.loads(ex.read()).get('reason', '')
        assert reject and ex.code in reject, (phase, path, ex.code, reason)


cfg = request('a9/config')
assert cfg['wallet_login_enabled'] and cfg['payment_enabled']
assert request('a9/tonconnect-manifest')['url'] == 'https://fixture.invalid'
challenge = request('auth/a9/challenge', {})
assert challenge['purpose'] == 'login' and challenge['domain'] == 'fixture.invalid'
request('auth/a9/verify', {}, reject=(400,401,403))
session = request('auth/login', {'email':'fixture@example.invalid', 'password':os.environ['FIXTURE_PASSWORD']})
headers['Authorization'] = 'Bearer ' + session['access_token']
if phase != 'baseline':
    active = phase == 'candidate'
    # A different authenticated account must never inherit a cached method.
    original = headers['Authorization']
    other = request('auth/login', {'email':'unlisted@example.invalid', 'password':os.environ['FIXTURE_PASSWORD']})
    for token, allowed in [(original,active),('Bearer ' + other['access_token'],False),(original,active)]:
        headers['Authorization'] = token
        info = request('payment/checkout-info')
        assert info['a9']['enabled'] is allowed
        assert ('a9' in info['methods']) is allowed
        if not allowed:
            for kind, amount, plan in [('balance',9.99,0), ('subscription',19.99,502)]:
                request('payment/orders', dict(amount=amount, payment_type='a9', order_type=kind, plan_id=plan), reject=(503,))
    if active:
        for kind, amount, plan in [('balance',9.99,0), ('subscription',19.99,502)]:
            order = dict(amount=amount, payment_type='a9', order_type=kind, plan_id=plan)
            request('payment/orders', order)
            request('payment/orders', order, reject=(409,))
print('PASS',phase,'readiness, wallet challenge, rejection of unsigned login, fixture login and checkout policy')
PY
}
launch baseline false 8080
# Migration 206 seeds a guest, so bootstrap may deliberately skip admin
# creation. Use a separate temporary regular user, without changing the guest.
sql -v password="$FIXTURE_PASSWORD" <<'SQL'
CREATE EXTENSION IF NOT EXISTS pgcrypto;
INSERT INTO users(email,password_hash,role,status)
VALUES ('fixture@example.invalid',crypt(:'password',gen_salt('bf',10)),'user','active'),
       ('unlisted@example.invalid',crypt(:'password',gen_salt('bf',10)),'user','active');
SQL
fixture_id=$(sql -c "SELECT id FROM users WHERE email='fixture@example.invalid'")
[[ "$fixture_id" =~ ^[1-9][0-9]*$ ]]
probe baseline
[[ "$(sql -c "SELECT count(*) FROM schema_migrations WHERE filename ~ '^21[78]_'")" == 2 ]]
[[ "$(sql -c "SELECT count(*) FROM schema_migrations WHERE filename ~ '^(219|220|221)_'")" == 0 ]]
sql <<'SQL'
INSERT INTO settings(key,value) VALUES ('payment_enabled','true') ON CONFLICT (key) DO UPDATE SET value='true';
INSERT INTO a9_wallet_bindings(user_id,wallet_address,network,public_key_hex)
SELECT id,'0:'||repeat('c',64),'mainnet',repeat('d',64) FROM users WHERE email='fixture@example.invalid';
INSERT INTO groups(id,name,subscription_type,status) VALUES(501,'Lab','subscription','active');
INSERT INTO subscription_plans(id,name,group_id,price,validity_days,for_sale) VALUES(502,'Lab',501,19.99,30,true);
INSERT INTO shop_products(id,name,product_type,price_cny_minor,grant_usd_amount,stock_quantity,status)
VALUES(8431,'Synthetic item','platform_usd_balance',1250,3.25,1,'published');
INSERT INTO shop_orders(id,user_id,order_no,product_id,snapshot_name,snapshot_product_type,
 snapshot_price_cny_minor,snapshot_grant_usd_amount,payable_cny_minor)
SELECT 21,id,'S21',8431,'Synthetic item','platform_usd_balance',1250,3.25,1250 FROM users WHERE email='fixture@example.invalid';
INSERT INTO a9_payments(user_id,shop_order_id,order_no,network,jetton_master,merchant_wallet,payer_wallet,
 payment_memo,amount_a9_raw,expires_at,status)
SELECT user_id,id,order_no,'mainnet',repeat('a',66),repeat('b',66),repeat('c',66),'memo-21',125000000000,now()+interval '10 minutes','review'
FROM shop_orders WHERE id=21;
SQL
# Stop the legacy writer before any schema changes or non-shop issuance.
docker stop -t 20 "$instance" >/dev/null
# Two dispatch cycles are required for the default batch size of 100.
sql <<'SQL'
INSERT INTO financial_outbox_events(aggregate_type,aggregate_id,event_type,idempotency_key)
SELECT 'fixture',i::text,'fixture.check','cutover-fixture-'||i FROM generate_series(1,111) i;
SQL
launch candidate true 8081
active="$instance"
probe candidate
[[ "$(sql -c "SELECT count(*) FROM schema_migrations WHERE filename ~ '^(219|220|221)_'")" == 3 ]]
snapshot() {
  sql -c "SELECT id,order_type,order_no,status,amount_a9_raw,quote_a9_raw,quote_cny_minor,shop_order_id,payment_order_id,wallet_attempted FROM a9_payments ORDER BY id"
}
saved=$(snapshot)
[[ "$(sql -c "SELECT count(*) FROM a9_payments WHERE order_type='shop' AND shop_order_id=21 AND status='review' AND wallet_attempted AND quote_a9_raw IS NULL")" == 1 ]]
[[ "$(sql -c "SELECT count(DISTINCT a.order_type) FROM a9_payments a JOIN payment_orders p ON p.id=a.payment_order_id WHERE a.status='pending' AND NOT a.wallet_attempted AND a.quote_a9_raw=a.amount_a9_raw AND a.quote_cny_minor=p.pay_amount*100")" == 2 ]]
launch candidate false 8082
docker stop -t 20 "$active" >/dev/null
probe standby
[[ "$(snapshot)" == "$saved" ]]
[[ "$(sql -c 'SELECT count(*) FROM payment_orders')" == 2 ]]
echo 'PASS legacy review retained, recharge and subscription preserved once each on disabled standby'

for i in {1..80}; do
  processed=$(sql -c "SELECT count(*) FROM financial_outbox_events WHERE aggregate_type='fixture' AND status='processed' AND attempts=1")
  if [[ "$processed" == 111 ]]; then break; fi
  sleep 1
done
[[ "$processed" == 111 ]]
docker exec "$cache" redis-cli --json XRANGE financial:events - + | python3 -c '
import json, sys
entries = json.load(sys.stdin)
pairs = entries.items() if isinstance(entries, dict) else entries
events = [data if isinstance(data, dict) else dict(zip(data[::2], data[1::2])) for _, data in pairs]
keys = [e["idempotency_key"] for e in events if e["aggregate_type"] == "fixture"]
assert len(keys) == 111 and set(keys) == {f"cutover-fixture-{i}" for i in range(1,112)}
print("PASS 111 distinct fixture outbox notifications reached Redis across the switch")
'
