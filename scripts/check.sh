#!/usr/bin/env bash
# Repository gate: Go vet and tests (unit + PostgreSQL integration), sqlc drift,
# then web unit tests, lint, typecheck and production build, then an HTTP smoke
# run of both together. Needs `docker compose up -d db`.
set -euo pipefail
cd "$(dirname "$0")/.."

export TEST_DATABASE_URL="${TEST_DATABASE_URL:-postgres://hcr:hcr@localhost:5433/hcr_test?sslmode=disable}"
# The integration tests skip without a database; create the default one so they run.
docker compose exec -T db psql -q -U hcr -d hcr -c 'CREATE DATABASE hcr_test' >/dev/null 2>&1 || true

echo "== api: vet"
(cd api && go vet ./...)
echo "== api: test"
(cd api && go test -count=1 ./...)
if command -v sqlc >/dev/null 2>&1; then
  echo "== api: sqlc diff"
  (cd api && sqlc diff)
else
  echo "== api: sqlc diff SKIPPED (sqlc not installed)"
fi

echo "== web: unit"
(cd web && npm test --silent)
echo "== web: lint"
(cd web && npm run lint)
echo "== web: typecheck"
(cd web && npx next typegen >/dev/null && npx tsc --noEmit)
echo "== web: build"
(cd web && npm run build)
echo "== smoke: API and web over HTTP"
bash scripts/smoke.sh
echo "check: all gates passed"
