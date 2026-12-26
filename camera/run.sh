#!/usr/bin/env bash
set -e

# Load shared .env from project root first, then local .env.
if [ -f ../.env ]; then
  set -a
  # shellcheck disable=SC1091
  source ../.env
  set +a
fi
if [ -f .env ]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

export PORT="${PORT:-8080}"

echo "Starting YOLO Camera on http://localhost:${PORT}"
go run .
