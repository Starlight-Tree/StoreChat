#!/usr/bin/env bash
# ローカル用の .env を、乱数の値で作る。すでにあれば何もしない。値は表示しない。
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -e .env ]; then
  echo ".env はすでにあります。変えません。"
  exit 0
fi

random() { head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "$1"; }

umask 077
{
  echo "LOCAL_DB_PASSWORD=storechat-local"
  echo "JWT_SECRET=$(random 48)"
  echo "DEMO_EMAIL=demo@example.com"
  echo "DEMO_PASSWORD=$(random 16)"
  echo "ANTHROPIC_API_KEY="
} > .env
echo ".env を作りました。"
