#!/usr/bin/env bash
# Starts the API and the production web build on a throwaway database and runs
# scripts/smoke.mjs against them. Needs `docker compose up -d db` and a web
# build (`npm run build` in web/). Run by scripts/check.sh.
set -euo pipefail
cd "$(dirname "$0")/.."

API_PORT="${SMOKE_API_PORT:-18080}"
WEB_PORT="${SMOKE_WEB_PORT:-13000}"
DB=hcr_smoke
TMP="$(mktemp -d)"
export ADMIN_EMAIL=smoke-admin@example.test ADMIN_PASSWORD=smoke-admin-password

psql() { docker compose exec -T db psql -q -v ON_ERROR_STOP=1 -U hcr -d hcr "$@"; }
cleanup() {
  kill "${API_PID:-}" "${WEB_PID:-}" 2>/dev/null || true
  wait 2>/dev/null || true
  psql -c "DROP DATABASE IF EXISTS $DB WITH (FORCE)" >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT

psql -c "DROP DATABASE IF EXISTS $DB WITH (FORCE)" -c "CREATE DATABASE $DB"
export DATABASE_URL="postgres://hcr:hcr@localhost:5433/$DB?sslmode=disable"
(cd api && go build -o "$TMP/hcr" ./cmd/hcr)
"$TMP/hcr" import-buildings -file fixtures/buildings-fictional.csv -year 2024 -retrieved 2026-11-01 -source "fictional fixture" >/dev/null 2>&1

LISTEN_ADDR="127.0.0.1:$API_PORT" EVIDENCE_DIR="$TMP/evidence" "$TMP/hcr" serve >"$TMP/api.log" 2>&1 &
API_PID=$!
(cd web && TRUSTED_PROXY_HOPS=0 API_URL="http://127.0.0.1:$API_PORT" PORT="$WEB_PORT" HOSTNAME=127.0.0.1 NODE_ENV=production exec node server.mjs) >"$TMP/web.log" 2>&1 &
WEB_PID=$!

for url in "http://127.0.0.1:$API_PORT/healthz" "http://127.0.0.1:$WEB_PORT/how-it-works"; do
  for _ in $(seq 1 60); do
    curl -fsS -o /dev/null "$url" 2>/dev/null && continue 2
    sleep 0.5
  done
  echo "smoke: $url did not come up"; tail -20 "$TMP/api.log" "$TMP/web.log"; exit 1
done

if ! SMOKE_API="http://127.0.0.1:$API_PORT" SMOKE_WEB="http://127.0.0.1:$WEB_PORT" node scripts/smoke.mjs; then
  tail -20 "$TMP/api.log" "$TMP/web.log"; exit 1
fi

# With the API gone, a listing URL must say "unavailable", not "not found".
kill "$API_PID"; wait "$API_PID" 2>/dev/null || true
code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$WEB_PORT/listings/1")"
[ "$code" = 503 ] || { echo "smoke: listing URL with the API down answered $code, want 503"; exit 1; }
echo "smoke: API-down check passed"
