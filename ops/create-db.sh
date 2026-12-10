#!/usr/bin/env bash
# AlloyDB に、このアプリの DB とユーザーを作り、接続文字列を Secret Manager に入れる。
#   ops/create-db.sh <プロジェクト ID> <インスタンス URI> <postgres のパスワードが入った Secret の名前>
# 先に、terraform apply で入れ物（storechat-database-url）を作っておく。Docker と gcloud が要る。
# 接続文字列に値があれば、何もしない。パスワードと接続文字列は、表示も保存もしない。
set -euo pipefail
cd "$(dirname "$0")/.."
usage="使い方: ops/create-db.sh <プロジェクト ID> <インスタンス URI> <postgres のパスワードの Secret 名>"
project="${1:?$usage}"
instance="${2:?$usage}"
admin_secret="${3:?$usage}"
url_secret=storechat-database-url
proxy=storechat-db-setup-proxy

versions="$(gcloud secrets versions list "$url_secret" --project="$project" --filter=state=ENABLED --format='value(name)')"
if [ -n "$versions" ]; then
  echo "$url_secret には値があります。何もしません。"
  exit 0
fi

# 手元から AlloyDB につなぐ中継を、この実行のあいだだけ動かす
trap 'docker rm -f "$proxy" >/dev/null 2>&1 || true' EXIT
ALLOYDB_PROXY_TOKEN="$(gcloud auth print-access-token)" \
  docker run -d --name "$proxy" -e ALLOYDB_PROXY_TOKEN \
  gcr.io/alloydb-connectors/alloydb-auth-proxy:1.18.0 "$instance" --public-ip >/dev/null

# AlloyDB は、大文字・小文字・数字・記号を含むパスワードを求める
password="$(openssl rand -hex 24)Aa1-"
PGPASSWORD="$(gcloud secrets versions access latest --secret="$admin_secret" --project="$project")"
export PGPASSWORD
{
  printf '\\set password %s\n' "'$password'"
  cat ops/create-db.sql
} | docker run --rm -i --network "container:$proxy" -e PGPASSWORD postgres:18-alpine sh -c '
  for _ in $(seq 60); do pg_isready -h 127.0.0.1 -q && break; sleep 1; done
  exec psql -h 127.0.0.1 -U postgres -d postgres -q -v ON_ERROR_STOP=1'
unset PGPASSWORD

# ホスト名は、アプリの中のコネクタが使わない
printf 'postgres://storechat_app:%s@localhost/storechat?sslmode=disable' "$password" |
  gcloud secrets versions add "$url_secret" --project="$project" --data-file=- >/dev/null
echo "データベース storechat を作り、$url_secret に接続文字列を入れました。"
