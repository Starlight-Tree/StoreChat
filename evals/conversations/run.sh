#!/usr/bin/env bash
# 会話の探索を流す（docs/adr/0039-conversation-exploration.md）。開発コンテナの中で実行する:
#   evals/conversations/run.sh [--only S01] [--repeat 3] [--resume <番号>]
# 開発用の DB（データを入れたもの）を使う API を、確認用の画面とは別に起動する（Gemini は 18082、Claude は 18083）。
# 会話は Google（切り替え後は Anthropic）に送られる（架空のデータだけ）。
# 端末から流すと Claude のキーを聞く（空の Enter なら Gemini だけ。どこにも保存しない）。
set -euo pipefail
cd "$(dirname "$0")/../.."
[ -n "${STORECHAT_GEMINI_API_KEY:-}" ] || { echo "Gemini の無料キーがありません。" >&2; exit 1; }

# 評価用の venv（MLflow と Claude の公式 SDK。evals/requirements.txt。.devcontainer/post-create.sh が作る）
python=/home/vscode/venv-mlflow/bin/python
[ -x "$python" ] || { echo "評価用の venv がありません: $python" >&2; exit 1; }

if [ -z "${SIM_CLAUDE_KEY:-}" ] && [ -t 0 ]; then
  read -rs -p "Claude API のキーを貼って Enter（表示されません。Gemini だけなら、そのまま Enter）: " SIM_CLAUDE_KEY
  echo
fi
export SIM_CLAUDE_KEY="${SIM_CLAUDE_KEY:-}"
if [ -n "$SIM_CLAUDE_KEY" ] && ! "$python" -c "import anthropic" 2>/dev/null; then
  echo "Claude の SDK がないので、Gemini だけで流します。" >&2
  SIM_CLAUDE_KEY=""
fi

work="$(mktemp -d)"
pids=()
cleanup() {
  for pid in "${pids[@]:-}"; do
    [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

export SIM_API_URL="http://localhost:18082"

# ログインは、手元の「Google でログイン」と同じ偽の Google アカウント（google-local。初めてなら、API が作る）。会話は、その履歴に残る
(cd backend && go run ./cmd/migrate >/dev/null)
(cd backend && go build -o "$work/api" ./cmd/api)
PORT=18082 AI_PROVIDER=gemini GEMINI_API_KEY="$STORECHAT_GEMINI_API_KEY" CHAT_DAILY_QUESTIONS=1000 CHAT_DAILY_YEN=1000 \
  "$work/api" > "$work/gemini-api.log" 2>&1 &
pids+=("$!")
curl -s -o /dev/null --retry 100 --retry-delay 0 --retry-max-time 30 --retry-connrefused "$SIM_API_URL/"

if [ -n "$SIM_CLAUDE_KEY" ]; then
  export SIM_CLAUDE_API_URL="http://localhost:18083"
  # 費用の上限は、アプリの 1 日の上限でも止める
  PORT=18083 AI_PROVIDER=claude ANTHROPIC_API_KEY="$SIM_CLAUDE_KEY" ANTHROPIC_MODEL="${SIM_CLAUDE_MODEL:-claude-haiku-5-5}" CHAT_DAILY_QUESTIONS=1000 CHAT_DAILY_YEN="${SIM_YEN_CAP:-300}" \
    "$work/api" > "$work/claude-api.log" 2>&1 &
  pids+=("$!")
  curl -s -o /dev/null --retry 100 --retry-delay 0 --retry-max-time 30 --retry-connrefused "$SIM_CLAUDE_API_URL/"
fi

# 結果は MLflow に残る（docs/adr/0054-mlflow-evals.md）。サーバーが動いていなければ、起動する
bash scripts/mlflow.sh start
status=0
"$python" evals/conversations/simulate.py "$@" || status=$?
# 数字を、Git に入れる文書（docs/eval-results.md）に書き出す。変わった差分は、コミットの前に見る
"$python" evals/export.py || true
exit "$status"
