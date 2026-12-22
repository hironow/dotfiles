#!/usr/bin/env bash
set -euo pipefail
if [[ -n "${DOTFILES_PODMAN_RUN_MANIFEST:-}" || "${DOTFILES_E2E_REQUIRED:-}" == 1 ]]; then
  echo "Use manifest-aware tests/test_postgres_features.py for isolated database verification" >&2
  exit 2
fi
export PODMAN_COMPOSE_PROVIDER=podman-compose

# Verify basic PostgreSQL 19 features using psql inside the container.
# - Confirms server version
# - Checks for uuidv7() presence and calls it when available
# - Checks a virtual generated column in a temporary table
# Usage: bash scripts/verify-postgres.sh

# ─── Configuration ───
SERVICE=postgres
DB=postgres
USER=postgres

# ─── Dependency checks ───
command -v podman >/dev/null 2>&1 || { echo "❌ podman not found" >&2; exit 127; }
podman compose --in-pod=false version >/dev/null 2>&1 || { echo "❌ podman compose --in-pod=false not available" >&2; exit 127; }

echo "🔎 Verifying PostgreSQL 19 features (service: ${SERVICE})"

# Ensure service is running
{ running="$(podman compose --in-pod=false ps --quiet "$SERVICE" 2>/dev/null)" && [ -n "$running" ]; } || {
  echo "❌ Service '${SERVICE}' is not running. Start with: just emu-up or just emu-start" >&2
  exit 2
}

psql_cmd() {
  podman compose --in-pod=false exec -T "$SERVICE" psql -U "$USER" -d "$DB" -Atqc "$1"
}

# Version check
version=$(psql_cmd "show server_version;")
echo "• server_version: ${version}"
major=${version%%.*}
if [[ "$major" == "19" ]]; then
  echo "  ✅ Major version is 19"
else
  echo "Expected PostgreSQL 19, got ${major}" >&2
  exit 1
fi

# uuidv7() presence + sample value
has_uuidv7=$(psql_cmd "select exists (select 1 from pg_proc p join pg_namespace n on n.oid=p.pronamespace where p.proname='uuidv7' and n.nspname='pg_catalog');")
if [[ "$has_uuidv7" == "t" ]]; then
  echo "• uuidv7(): present"
  val=$(psql_cmd "select uuidv7();" || true)
  if [[ -n "${val:-}" ]]; then
    echo "  ✅ uuidv7() sample: ${val}"
  else
    echo "  ⚠️  uuidv7() call did not return a value"
  fi
else
  echo "• uuidv7(): not found"
fi

# The temporary table exists only in this psql session.
echo "• Generated column test"
pair=$(psql_cmd "create temporary table pg_gen_test(x int, y int generated always as (x*2) virtual);
  insert into pg_gen_test(x) values (5) returning x||'->'||y;")
echo "  ▶︎ sample row: ${pair}"

echo "✅ Verification complete"
