#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ ! -f .env ]]; then
  task_jwt_secret=$(python3 -c 'import secrets; print(secrets.token_hex(32))')
  task_db_password=${POSTGRES_PASSWORD:-talentgrid-local-only}
  umask 077
  cat > .env <<ENV
HOST=127.0.0.1
PORT=3102
DATABASE_URL=postgres://talentgrid:${task_db_password}@127.0.0.1:5432/talentgrid?sslmode=disable
JWT_SECRET=${task_jwt_secret}
AUTO_MIGRATE=true
ENV
fi
if command -v docker >/dev/null && docker info >/dev/null 2>&1; then
  docker compose up -d --wait
else
  echo "Docker is unavailable. Start PostgreSQL and set DATABASE_URL in .env before continuing."
fi
go run ./cmd/api
