#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

phone="13800138000"
database_url=""

usage() {
  cat <<'EOF'
Usage: bash scripts/seed-project-data.sh [--phone 13800138000] [--database-url URL]

Seeds demo data into the first project (owned by the given user). DATABASE_URL is read
from .env unless overridden.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --phone)
      phone="${2-}"
      shift 2
      ;;
    --database-url)
      database_url="${2-}"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

args=(--phone "$phone")
if [[ -n "$database_url" ]]; then
  args+=(--database-url "$database_url")
fi

go run ./cmd/seedprojectdata "${args[@]}"
