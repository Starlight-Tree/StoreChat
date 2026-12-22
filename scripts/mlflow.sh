#!/usr/bin/env bash
# MLflow の記録サーバー（開発用。docs/adr/0054-mlflow-evals.md）。開発コンテナの中で実行する。
#   scripts/mlflow.sh start    起動する（起動済みなら何もしない）
#   scripts/mlflow.sh stop     このスクリプトで起動したサーバーを止める
#   scripts/mlflow.sh status   動いているか
# 画面は http://localhost:5100（ホストへの転送は .devcontainer/docker-compose.yml の ports）。記録は SQLite のファイルと成果物のフォルダー。
# 本番には置かない。Go のバックエンドは、MLflow のサーバーを起動しなくても動く。
set -euo pipefail

home="${MLFLOW_HOME:-/home/vscode/mlflow}"
port="${MLFLOW_PORT:-5100}"
python="${MLFLOW_PYTHON:-/home/vscode/venv-mlflow/bin/python}"
url="http://127.0.0.1:$port"

running() { curl -sf "$url/health" >/dev/null 2>&1; }

case "${1:-status}" in
  start)
    if running; then echo "起動済み: $url"; exit 0; fi
    [ -x "$python" ] || { echo "MLflow の venv がありません: $python（.devcontainer/post-create.sh が作る）" >&2; exit 1; }
    mkdir -p "$home/artifacts"
    nohup "$python" -m mlflow server --host 0.0.0.0 --port "$port" \
      --backend-store-uri "sqlite:///$home/mlflow.db" --artifacts-destination "$home/artifacts" \
      > "$home/server.log" 2>&1 &
    echo $! > "$home/server.pid"
    curl -s -o /dev/null --retry 60 --retry-delay 1 --retry-connrefused "$url/health" \
      || { echo "起動できません。$home/server.log を見てください" >&2; exit 1; }
    echo "起動しました: $url"
    ;;
  stop)
    if [ -f "$home/server.pid" ] && kill "$(cat "$home/server.pid")" 2>/dev/null; then
      rm -f "$home/server.pid"
      echo "止めました"
    else
      echo "このスクリプトで起動したサーバーは、動いていません"
    fi
    ;;
  status)
    if running; then echo "動いています: $url"; else echo "止まっています"; exit 1; fi
    ;;
  *)
    echo "使い方: scripts/mlflow.sh start|stop|status" >&2
    exit 2
    ;;
esac
