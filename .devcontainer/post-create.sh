#!/usr/bin/env bash
# 開発コンテナを作ったあとに 1 回だけ実行する。秘密は扱わない。
set -euo pipefail

# 名前付きボリュームは root 所有で作られることがある
sudo chown -R vscode:vscode /home/vscode/.claude /home/vscode/go /home/vscode/.cache /home/vscode/mlflow \
  /workspaces/StoreChat/frontend/node_modules /workspaces/StoreChat/frontend/.next

# 開発ツール（Go・Node・psql・Hurl・govulncheck）。初めての取得は 2〜3 分かかる（docs/adr/0050-nix-tools.md）。
# テストの間だけ動かす DB（PostgreSQL）と Auth エミュレーター（firebase-tools。取得に約 2 分）も、ここで入る
# （docs/adr/0085-test-services-per-run.md）
bash /workspaces/StoreChat/scripts/tools.sh

# コミット前の検査（CLAUDE.md）
git -C /workspaces/StoreChat config core.hooksPath .githooks

# 予測を作るプログラム（forecaster/）の Python
python3 -m venv /home/vscode/venv-forecaster
/home/vscode/venv-forecaster/bin/pip install -q -r /workspaces/StoreChat/forecaster/requirements.txt

# 評価の実行と記録（evals/。MLflow と Claude の公式 SDK。docs/adr/0054-mlflow-evals.md）。約 850 MB。本番の画像には入れない
python3 -m venv /home/vscode/venv-mlflow
/home/vscode/venv-mlflow/bin/pip install -q -r /workspaces/StoreChat/evals/requirements.txt

for tool in go node npm psql hurl python3 git; do
  command -v "$tool" >/dev/null || echo "見つかりません: $tool" >&2
done
