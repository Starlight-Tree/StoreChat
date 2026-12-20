#!/usr/bin/env bash
# AlloyDB に、レジ・在庫・会員のシステムの DB（storechat_source）を作る（docs/adr/0047-source-databases-cdc.md）。
#   ops/create-source-db.sh <プロジェクト ID> <インスタンス URI> <postgres のパスワードの Secret 名>
#       DB と利用者を作り、接続の秘密を Secret Manager に入れる
#   ops/create-source-db.sh <プロジェクト ID> <インスタンス URI> <postgres のパスワードの Secret 名> replication
#       データを入れた後に、publication とスロットを作る
# 先に、terraform apply（source_database=true）で秘密の入れ物を作っておく。Docker と gcloud が要る。
# 値がある秘密の利用者は、パスワードを変えない。パスワードと接続文字列は、表示も保存もしない。
set -euo pipefail
cd "$(dirname "$0")/.."
usage="使い方: ops/create-source-db.sh <プロジェクト ID> <インスタンス URI> <postgres のパスワードの Secret 名> [replication]"
project="${1:?$usage}"
instance="${2:?$usage}"
admin_secret="${3:?$usage}"
step="${4:-database}"
case "$step" in
  database | replication) ;;
  *)
    echo "$usage" >&2
    exit 2
    ;;
esac
proxy=storechat-source-setup-proxy

# 有効な版の名前（値が無ければ空）。gcloud が失敗したら、ここで止まる
versions() { gcloud secrets versions list "$1" --project="$project" --filter=state=ENABLED --format='value(name)'; }
# AlloyDB は、大文字・小文字・数字・記号を含むパスワードを求める
new_password() { printf '%sAa1-' "$(openssl rand -hex 24)"; }
put() { gcloud secrets versions add "$1" --project="$project" --data-file=- >/dev/null; }

if [ "$step" = database ]; then
  writer_versions="$(versions storechat-source-writer-url)"
  reader_versions="$(versions storechat-source-reader-url)"
  cdc_versions="$(versions storechat-source-cdc-password)"
fi

# 手元から AlloyDB につなぐ中継を、この実行のあいだだけ動かす
trap 'docker rm -f "$proxy" >/dev/null 2>&1 || true' EXIT
ALLOYDB_PROXY_TOKEN="$(gcloud auth print-access-token)" \
  docker run -d --name "$proxy" -e ALLOYDB_PROXY_TOKEN \
  gcr.io/alloydb-connectors/alloydb-auth-proxy:1.18.0 "$instance" --public-ip >/dev/null

PGPASSWORD="$(gcloud secrets versions access latest --secret="$admin_secret" --project="$project")"
export PGPASSWORD

# 標準入力の SQL を、指定したデータベースに、管理者で流す
run_sql() {
  docker run --rm -i --network "container:$proxy" -e PGPASSWORD postgres:18-alpine sh -c '
    for _ in $(seq 60); do pg_isready -h 127.0.0.1 -q && break; sleep 1; done
    exec psql -h 127.0.0.1 -U postgres -d "$0" -q -v ON_ERROR_STOP=1' "$1"
}

if [ "$step" = replication ]; then
  run_sql storechat_source <ops/source-replication.sql >/dev/null
  echo "publication とスロット storechat_source を作りました。"
  exit 0
fi

writer="" reader="" cdc=""
if [ -z "$writer_versions" ]; then writer="$(new_password)"; fi
if [ -z "$reader_versions" ]; then reader="$(new_password)"; fi
if [ -z "$cdc_versions" ]; then cdc="$(new_password)"; fi
{
  if [ -n "$writer" ]; then printf '\\set writer_password %s\n' "'$writer'"; fi
  if [ -n "$reader" ]; then printf '\\set reader_password %s\n' "'$reader'"; fi
  if [ -n "$cdc" ]; then printf '\\set cdc_password %s\n' "'$cdc'"; fi
  cat ops/source-db.sql
} | run_sql postgres
echo "データベース storechat_source と利用者を用意しました。"

# 接続文字列のホスト名は、アプリの中のコネクタが使わない
url() { printf 'postgres://%s:%s@localhost/storechat_source?sslmode=disable' "$1" "$2"; }
if [ -n "$writer" ]; then
  url storechat_source_writer "$writer" | put storechat-source-writer-url
  echo "storechat-source-writer-url: 入れました。"
fi
if [ -n "$reader" ]; then
  url storechat_source_reader "$reader" | put storechat-source-reader-url
  echo "storechat-source-reader-url: 入れました。"
fi
if [ -n "$cdc" ]; then
  printf '%s' "$cdc" | put storechat-source-cdc-password
  echo "storechat-source-cdc-password: 入れました。"
fi
