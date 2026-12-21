#!/usr/bin/env bash
# 開発コンテナを作ったあとに 1 回だけ実行する。秘密は扱わない。
set -euo pipefail

# 名前付きボリュームは root 所有で作られることがある
sudo chown -R vscode:vscode /home/vscode/.claude /home/vscode/go /home/vscode/.cache \
  /workspaces/StoreChat/frontend/node_modules /workspaces/StoreChat/frontend/.next

# 開発ツール（Go・Node・psql・Hurl・govulncheck）。初めての取得は 2〜3 分かかる（docs/adr/0050-nix-tools.md）
bash /workspaces/StoreChat/scripts/tools.sh

# コミット前の検査（AGENTS.md）
git -C /workspaces/StoreChat config core.hooksPath .githooks

# 予測を作るプログラム（forecaster/）の Python
python3 -m venv /home/vscode/venv-forecaster
/home/vscode/venv-forecaster/bin/pip install -q -r /workspaces/StoreChat/forecaster/requirements.txt

# 会話の探索（evals/conversations/）の Python
python3 -m venv /home/vscode/venv-conversations
/home/vscode/venv-conversations/bin/pip install -q -r /workspaces/StoreChat/evals/conversations/requirements.txt

for tool in go node npm psql hurl python3 git; do
  command -v "$tool" >/dev/null || echo "見つかりません: $tool" >&2
done
