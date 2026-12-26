#!/usr/bin/env bash
# Push semua perubahan ke GitHub.
# Cara pakai: ./push.sh [pesan commit]
# Tanpa pesan, pesan default dipakai.

set -euo pipefail

BRANCH="main"
MESSAGE="${1:-Update}"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "Bukan folder git. Jalankan script ini di dalam repo."
  exit 1
fi

CURRENT_BRANCH="$(git rev-parse --abbrev-ref HEAD)"
if [ "$CURRENT_BRANCH" != "$BRANCH" ]; then
  echo "Pindah ke branch $BRANCH..."
  git checkout "$BRANCH"
fi

# Ada perubahan?
if [ -z "$(git status --porcelain)" ]; then
  echo "Tidak ada perubahan untuk di-push."
  exit 0
fi

echo "Menambahkan semua file..."
git add -A

# Set email & name git kalau belum ada
if ! git config user.email >/dev/null 2>&1; then
  echo "Belum ada email git. Masukkan email kamu:"
  read -r GIT_EMAIL
  echo "Masukkan nama kamu:"
  read -r GIT_NAME
  git config user.email "$GIT_EMAIL"
  git config user.name "$GIT_NAME"
fi

echo "Melakukan commit: $MESSAGE"
git commit -m "$MESSAGE"

echo "Menarik perubahan remote dulu..."
git pull --rebase origin "$BRANCH"

echo "Meng-push ke remote..."
git push origin "$BRANCH"

echo "Selesai. Branch $BRANCH sudah ter-update di GitHub."