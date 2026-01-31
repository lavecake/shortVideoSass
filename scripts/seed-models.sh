#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"

usage() {
  cat <<'USAGE'
Seed (upsert) rows into the Postgres `models` table.

This script runs a small Go program (cmd/seedmodels) and reads DATABASE_URL from .env / env.

Note:
  - When NOT using --dry-run, seeding will delete existing rows in `models` first, then insert from the JSON file.

Usage:
  bash scripts/seed-models.sh [--file PATH] [--dry-run] [--database-url URL]

Options:
  --file PATH         JSON file path (default: db/seeds/models.json)
  --dry-run           Validate + print operations, no DB writes
  --database-url URL  Override DATABASE_URL (otherwise uses env/.env)
USAGE
}

die() { echo "error: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"; }

file="db/seeds/models.json"
dry_run="0"
database_url=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --help|-h)
      usage
      exit 0
      ;;
    --file)
      [[ $# -ge 2 ]] || die "--file requires a path"
      file="$2"
      shift 2
      ;;
    --dry-run)
      dry_run="1"
      shift
      ;;
    --database-url)
      [[ $# -ge 2 ]] || die "--database-url requires a value"
      database_url="$2"
      shift 2
      ;;
    *)
      die "unknown arg: $1 (use --help)"
      ;;
  esac
done

need go

args=(--file "$file")
if [[ "$dry_run" == "1" ]]; then
  args+=(--dry-run)
fi
if [[ -n "$database_url" ]]; then
  args+=(--database-url "$database_url")
fi

cd "$ROOT_DIR"
go run ./cmd/seedmodels "${args[@]}"
