#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
SCHEMA_FILE_DEFAULT="$ROOT_DIR/db/schema.sql"

usage() {
  cat <<'USAGE'
Initialize InspoFlow database schema (db/schema.sql).

Modes:
  - Local: uses `psql "$DATABASE_URL" -f db/schema.sql`
  - Docker: uses `docker compose exec db psql ... < db/schema.sql`

Usage:
  bash scripts/init-db.sh [--local|--docker] [--schema PATH]

Options:
  --local         Apply schema using local `psql` + $DATABASE_URL (default if db container not running)
  --docker        Apply schema by executing `psql` inside the compose `db` service (default if db container running)
  --schema PATH   Override schema file path (default: db/schema.sql)

Env (docker mode, optional):
  POSTGRES_USER / POSTGRES_DB (defaults: inspoflow)
USAGE
}

die() { echo "error: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"; }

load_dotenv_if_present() {
  local env_file="$ROOT_DIR/.env"
  if [[ -f "$env_file" ]]; then
    set -a
    # shellcheck disable=SC1090
    source "$env_file"
    set +a
  fi
}

schema_file="$SCHEMA_FILE_DEFAULT"
mode="auto"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --help|-h)
      usage
      exit 0
      ;;
    --schema)
      [[ $# -ge 2 ]] || die "--schema requires a path"
      schema_file="$2"
      shift 2
      ;;
    --local)
      mode="local"
      shift
      ;;
    --docker)
      mode="docker"
      shift
      ;;
    *)
      die "unknown arg: $1 (use --help)"
      ;;
  esac
done

load_dotenv_if_present

[[ -f "$schema_file" ]] || die "schema file not found: $schema_file"

is_db_container_running() {
  if ! command -v docker >/dev/null 2>&1; then
    return 1
  fi
  if ! docker compose version >/dev/null 2>&1; then
    return 1
  fi
  local cid
  cid="$(docker compose -f "$ROOT_DIR/docker-compose.yml" ps -q db 2>/dev/null || true)"
  [[ -n "$cid" ]] || return 1
  local status
  status="$(docker inspect -f '{{.State.Status}}' "$cid" 2>/dev/null || true)"
  [[ "$status" == "running" ]]
}

if [[ "$mode" == "auto" ]]; then
  if is_db_container_running; then
    mode="docker"
  else
    mode="local"
  fi
fi

if [[ "$mode" == "local" ]]; then
  need psql
  [[ -n "${DATABASE_URL:-}" ]] || die "DATABASE_URL is empty (set it in .env or shell)"
  echo "Applying schema via local psql -> DATABASE_URL"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$schema_file"
  echo "Done."
  exit 0
fi

if [[ "$mode" == "docker" ]]; then
  need docker

  # Best-effort: ensure db is up (safe even if already running).
  docker compose -f "$ROOT_DIR/docker-compose.yml" up -d db >/dev/null

  postgres_user="${POSTGRES_USER:-inspoflow}"
  postgres_db="${POSTGRES_DB:-inspoflow}"

  echo "Applying schema via docker compose exec -> db (user=$postgres_user db=$postgres_db)"
  # Use stdin so we don't rely on schema path existing inside the container filesystem.
  docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T db \
    psql -v ON_ERROR_STOP=1 -U "$postgres_user" -d "$postgres_db" -f /dev/stdin <"$schema_file"
  echo "Done."
  exit 0
fi

die "unsupported mode: $mode"
