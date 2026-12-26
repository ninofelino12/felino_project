#!/usr/bin/env bash
set -e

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

# Prefer a virtualenv if present
if [ -d .venv ]; then
  source .venv/bin/activate
fi

echo "Starting YOLO Labeling on http://localhost:${YOLO_PORT:-5000}"
python3 main.py