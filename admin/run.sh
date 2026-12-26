#!/usr/bin/env bash
set -e

# Load shared .env from project root first, then local .env.
if [ -f ../.env ]; then
  set -a
  source ../.env
  set +a
fi
if [ -f .env ]; then
  set -a
  source .env
  set +a
fi

export ADMIN_PORT="${ADMIN_PORT:-${PORT:-8081}}"
export PORT="$ADMIN_PORT"

echo "Starting Admin on http://localhost:${ADMIN_PORT}"
go run .
