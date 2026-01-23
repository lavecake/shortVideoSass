#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MIGRATIONS_DIR_DEFAULT="$ROOT_DIR/db/migrations"

usage() {
  cat <<'USAGE'
Apply incremental SQL migrations in db/migrations.

Conventions:
  - Migration files are *.sql under db/migrations (applied in lexicographic order).
  - Migration files should NOT include BEGIN/COMMIT; this script wraps each file in a transaction.
  - Applied migrations are tracked in a table: schema_migrations(version text primary key, applied_at timestamptz).

Usage:
  bash scripts/migrate-db.sh [--local|--docker] [--dir PATH]

Options:
  --local       Apply via local `psql` + $DATABASE_URL (default if db container not running)
  --docker      Apply via `docker compose exec db psql ...` (default if db container running)
  --dir PATH    Override migrations dir (default: db/migrations)

Env (local mode):
  DATABASE_URL  e.g. postgres://user:pass@host:5432/db?sslmode=disable

Env (docker mode, optional):
  POSTGRES_USER / POSTGRES_DB (defaults: inspoflow)
USAGE
}

die() { echo "error: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"; }

sql_escape_literal() {
  local s="$1"
  s="${s//\'/\'\'}"
  printf '%s' "$s"
}

load_dotenv_if_present() {
  local env_file="$ROOT_DIR/.env"
  if [[ -f "$env_file" ]]; then
    set -a
    # shellcheck disable=SC1090
    source "$env_file"
    set +a
  fi
}

migrations_dir="$MIGRATIONS_DIR_DEFAULT"
mode="auto"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --help|-h)
      usage
      exit 0
      ;;
    --dir)
      [[ $# -ge 2 ]] || die "--dir requires a path"
      migrations_dir="$2"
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

[[ -d "$migrations_dir" ]] || die "migrations dir not found: $migrations_dir"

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

psql_local() {
  need psql
  [[ -n "${DATABASE_URL:-}" ]] || die "DATABASE_URL is empty (set it in .env or shell)"
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f /dev/stdin
}

psql_docker() {
  need docker
  docker compose -f "$ROOT_DIR/docker-compose.yml" up -d db >/dev/null

  local postgres_user postgres_db
  postgres_user="${POSTGRES_USER:-inspoflow}"
  postgres_db="${POSTGRES_DB:-inspoflow}"

  docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T db \
    psql -v ON_ERROR_STOP=1 -U "$postgres_user" -d "$postgres_db" -f /dev/stdin
}

apply_psql() {
  if [[ "$mode" == "local" ]]; then
    psql_local
    return 0
  fi
  if [[ "$mode" == "docker" ]]; then
    psql_docker
    return 0
  fi
  die "unsupported mode: $mode"
}

ensure_migrations_table() {
  cat <<'SQL' | apply_psql
CREATE TABLE IF NOT EXISTS schema_migrations (
  version text PRIMARY KEY,
  applied_at timestamptz NOT NULL DEFAULT now()
);
SQL
}

is_applied() {
  local version="$1"
  local version_sql
  version_sql="$(sql_escape_literal "$version")"
  local q
  q=$(
    cat <<SQL
SELECT 1
FROM schema_migrations
WHERE version = '$version_sql'
LIMIT 1;
SQL
  )

  if [[ "$mode" == "local" ]]; then
    need psql
    [[ -n "${DATABASE_URL:-}" ]] || die "DATABASE_URL is empty (set it in .env or shell)"
    local out
    out="$(psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -tA -c "$q" 2>/dev/null || true)"
    [[ "$out" == "1" ]]
    return
  fi

  if [[ "$mode" == "docker" ]]; then
    need docker
    docker compose -f "$ROOT_DIR/docker-compose.yml" up -d db >/dev/null

    local postgres_user postgres_db out
    postgres_user="${POSTGRES_USER:-inspoflow}"
    postgres_db="${POSTGRES_DB:-inspoflow}"
    out="$(docker compose -f "$ROOT_DIR/docker-compose.yml" exec -T db \
      psql -v ON_ERROR_STOP=1 -U "$postgres_user" -d "$postgres_db" -tA -c "$q" 2>/dev/null || true)"
    [[ "$out" == "1" ]]
    return
  fi

  die "unsupported mode: $mode"
}

apply_migration_file() {
  local file="$1"
  local version
  version="$(basename "$file")"
  local version_sql
  version_sql="$(sql_escape_literal "$version")"

  if is_applied "$version"; then
    echo "Skip (already applied): $version"
    return 0
  fi

  echo "Apply: $version"

  local tmp
  tmp="$(mktemp)"
  trap 'rm -f "$tmp"' RETURN

  {
    echo "BEGIN;"
    cat "$file"
    echo
    echo "INSERT INTO schema_migrations (version) VALUES ('$version_sql');"
    echo "COMMIT;"
  } >"$tmp"

  apply_psql <"$tmp"
}

ensure_migrations_table

shopt -s nullglob
files=("$migrations_dir"/*.sql)
shopt -u nullglob

if [[ ${#files[@]} -eq 0 ]]; then
  echo "No migrations found in: $migrations_dir"
  exit 0
fi

for f in "${files[@]}"; do
  apply_migration_file "$f"
done

echo "Done."
