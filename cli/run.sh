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

echo "Starting Neon TUI Explorer"
go run .
