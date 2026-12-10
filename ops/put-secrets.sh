#!/usr/bin/env bash
# 公開先の Secret Manager に、秘密の値を入れる。人が、自分の端末で実行する。値は表示も保存もしない。
#   ops/put-secrets.sh <GCP のプロジェクト ID>
# 先に、terraform apply で入れ物を作っておく。
set -euo pipefail
project="${1:?使い方: ops/put-secrets.sh <GCP のプロジェクト ID>}"

put() { # $1: Secret の名前。値は標準入力
  gcloud secrets versions add "$1" --project="$project" --data-file=- >/dev/null
  echo "$1: 入れました。"
}

ask() { # $1: Secret の名前 / $2: 聞くときの文
  local value
  read -rs -p "$2（表示されません。変えないときは空のまま Enter）: " value
  echo
  if [ -n "$value" ]; then
    printf '%s' "$value" | put "$1"
  else
    echo "$1: 変えません。"
  fi
}

ask storechat-database-url "DB の接続文字列 postgres://ユーザー:パスワード@localhost/DB名?sslmode=disable"
ask storechat-anthropic-api-key "Claude API のキー"
ask storechat-demo-password "デモ用ユーザーのパスワード（8 文字以上）"

read -r -p "ログインの署名の鍵を新しく作りますか？（初回は y。作り直すと、ログイン中の人は入り直しになる）[y/N]: " answer
if [ "$answer" = y ]; then
  head -c 48 /dev/urandom | base64 | tr -d '\n' | put storechat-jwt-secret
fi
