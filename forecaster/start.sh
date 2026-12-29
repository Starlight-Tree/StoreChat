#!/bin/sh
# 予測を動かす。ALLOYDB_INSTANCE（インスタンスの URI）があるときだけ、AlloyDB へつなぐ中継を先に起動する（docs/adr/0089-forecast-after-batch.md）。
# 終了コードは、予測のプログラムのもの。引数は、そのまま渡す。
set -eu
if [ -n "${ALLOYDB_INSTANCE:-}" ]; then
  alloydb-auth-proxy --public-ip --health-check "$ALLOYDB_INSTANCE" &
  proxy=$!
  trap 'kill "$proxy" 2>/dev/null || true; wait "$proxy" 2>/dev/null || true' EXIT
  alloydb-auth-proxy wait --max 60s
fi
python run.py "$@"
