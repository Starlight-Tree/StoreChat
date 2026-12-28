#!/usr/bin/env bash
# evals を流す。開発コンテナの中で実行する: scripts/evals.sh
# 開発用の DB（データを入れたもの）を使う API を起動して、本物の Claude API に質問する。費用がかかる。
# Claude API のキーは、環境変数 ANTHROPIC_API_KEY。無ければ、端末の非表示の入力欄で聞く（どこにも保存しない）。
# GitHub Actions では、キーを置かず WIF（ANTHROPIC_FEDERATION_RULE_ID ほか）で入る（.github/workflows/questions-eval.yml。docs/adr/0061-question-evals-on-actions.md）。
# 用意した集計で答えられない質問の 10 問（3 回ずつ）は、EVAL_CASES=explorations.json と、調べる AI の名前 DATA_AGENT を付ける（docs/adr/0072-bigquery-fallback.md）。
# 採用した SQL を見本に付ける評価は、EVAL_CASES=adoptions.json（docs/adr/0075-adopted-queries.md）。
# 変えられる値: FORECASTER_PYTHON・MLFLOW_PYTHON（venv の python）、EVAL_DAILY_QUESTIONS・EVAL_DAILY_YEN・EVAL_DAILY_EXPLORATIONS（API の上限）、
# MLFLOW_TRACKING_URI（記録先。決めたときは、開発用のサーバーを起動せず、docs/eval-results.md にも書き出さない）。
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -z "${ANTHROPIC_API_KEY:-}" ] && [ -t 0 ]; then
  read -rs -p "Claude API のキーを貼って Enter（表示されません）: " ANTHROPIC_API_KEY
  echo
fi
export ANTHROPIC_API_KEY="${ANTHROPIC_API_KEY:-}"
[ -n "$ANTHROPIC_API_KEY" ] || [ -n "${ANTHROPIC_FEDERATION_RULE_ID:-}" ] || echo "Claude API のキーがありません。チャットは失敗します。" >&2
mlflow_python="${MLFLOW_PYTHON:-/home/vscode/venv-mlflow/bin/python}"

port=18081
work="$(mktemp -d)"
api_pid=""
cleanup() {
  [ -n "$api_pid" ] && kill "$api_pid" 2>/dev/null || true
  wait 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

export EVAL_API_URL="http://localhost:$port"

# ログインは、手元の「Google でログイン」と同じ偽の Google アカウント（google-local）と、同時に流すための 2 人目（google-eval-2）。
# 初めてなら、API が作る。質問は、その履歴に残る
(cd backend && go run ./cmd/migrate >/dev/null) # 表の追加があれば反映する
(cd forecaster && "${FORECASTER_PYTHON:-/home/vscode/venv-forecaster/bin/python}" run.py) # 予測がなければ作る
(cd backend && go build -o "$work/api" ./cmd/api)
# 利用の上限は、evals の問数や、同じ日に流し直した費用で止まらない値にする（GitHub Actions は、1 回の実行の上限として小さくする）
PORT="$port" AI_PROVIDER=claude CHAT_DAILY_QUESTIONS="${EVAL_DAILY_QUESTIONS:-1000}" CHAT_DAILY_YEN="${EVAL_DAILY_YEN:-1000}" \
  EXPLORE_DAILY_ANSWERS="${EVAL_DAILY_EXPLORATIONS:-1000}" EXPLORATION_REVIEWERS=google-local@example.com \
  "$work/api" > "$work/api.log" 2>&1 &
api_pid="$!"
curl -s -o /dev/null --retry 100 --retry-delay 0 --retry-max-time 30 --retry-connrefused "$EVAL_API_URL/"

# 結果は MLflow に残る（docs/adr/0054-mlflow-evals.md）。記録先を決めていなければ、開発用のサーバーを（動いていなければ起動して）使う
[ -n "${MLFLOW_TRACKING_URI:-}" ] || bash scripts/mlflow.sh start
status=0
"$mlflow_python" evals/run.py || status=$?
# 数字を、Git に入れる文書（docs/eval-results.md）に書き出す。変わった差分は、コミットの前に見る
[ -n "${MLFLOW_TRACKING_URI:-}" ] || "$mlflow_python" evals/export.py || true
if [ "$status" != 0 ]; then
  echo "--- API のログ（末尾）" >&2
  grep -v '"status":200,' "$work/api.log" | tail -n 40 >&2 || true
fi
exit "$status"
