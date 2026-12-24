#!/usr/bin/env bash
# 本番の DB の売上から予測を作り、同じ DB に入れる（docs/adr/0012-forecasting.md）。
#   ops/forecast.sh <プロジェクト ID> <インスタンス URI> [--force]
# 予測のプログラムは、手元の Docker で動かす。Docker と gcloud が要る。
# データの最終日までの予測が入っていれば、何もしない（作り直すときは --force）。接続文字列は、表示も保存もしない。
# 3 つ目からの引数は、予測のプログラム（forecaster/run.py）に渡す。
set -euo pipefail
cd "$(dirname "$0")/.."
usage="使い方: ops/forecast.sh <プロジェクト ID> <インスタンス URI> [--force]"
project="${1:?$usage}"
instance="${2:?$usage}"
proxy=storechat-forecast-proxy

docker build -q -t storechat-forecaster forecaster >/dev/null

# 手元から AlloyDB につなぐ中継を、この実行のあいだだけ動かす
trap 'docker rm -f "$proxy" >/dev/null 2>&1 || true' EXIT
ALLOYDB_PROXY_TOKEN="$(gcloud auth print-access-token)" \
  docker run -d --name "$proxy" -e ALLOYDB_PROXY_TOKEN \
  gcr.io/alloydb-connectors/alloydb-auth-proxy:1.18.0 "$instance" --public-ip >/dev/null
docker run --rm --network "container:$proxy" postgres:18-alpine sh -c '
  for _ in $(seq 60); do pg_isready -h 127.0.0.1 -q && exit 0; sleep 1; done
  echo "DB につながりません" >&2; exit 1'

DATABASE_URL="$(gcloud secrets versions access latest --secret=storechat-database-url --project="$project")"
export DATABASE_URL
# 学習の間（約 20 分）は接続が何もしないので、AlloyDB の idle_session_timeout で切られる（2026-12-24）。この接続だけ上限を外す
docker run --rm --network "container:$proxy" -e DATABASE_URL -e PGOPTIONS="-c idle_session_timeout=0" storechat-forecaster "${@:3}"
