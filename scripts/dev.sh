#!/usr/bin/env bash
# 手元で画面を動かす。開発コンテナの中で実行する: scripts/dev.sh → http://localhost:3700（止めるときは Ctrl+C）
# 初回は、データと予測を作って DB に入れる（数分かかる）。
# 環境変数 ANTHROPIC_API_KEY が無ければ、決まった質問にだけ答える偽の AI を使う。
set -euo pipefail
cd "$(dirname "$0")/.."

random() { head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "$1"; }
export DEMO_EMAIL="${DEMO_EMAIL:-demo@example.com}"
export DEMO_PASSWORD="${DEMO_PASSWORD:-$(random 12)}" # 指定しなければ、起動のたびに変わる

work="$(mktemp -d)"
pids=()
cleanup() {
  for pid in "${pids[@]:-}"; do
    [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

(cd backend && go run ./cmd/migrate && go run ./cmd/seed)
# 予測がなければ作る（約 1 分）
(cd forecaster && /home/vscode/venv-forecaster/bin/python run.py)
(cd backend && go build -o "$work/api" ./cmd/api && go build -o "$work/fakeai" ./e2e/fakeai)

if [ -z "${ANTHROPIC_API_KEY:-}" ]; then
  echo "Claude API のキーがないので、偽の AI を使います。答えるのは、backend/e2e/fakeai/main.go にある質問だけです。"
  PORT=18099 "$work/fakeai" > "$work/fakeai.log" 2>&1 &
  pids+=("$!")
  export ANTHROPIC_BASE_URL=http://localhost:18099 ANTHROPIC_API_KEY=dev-dummy-key
fi
PORT=8080 JWT_SECRET="$(random 48)" "$work/api" > "$work/api.log" 2>&1 &
pids+=("$!")

(cd frontend && NEXT_TELEMETRY_DISABLED=1 npx next build > "$work/web-build.log" 2>&1) || { cat "$work/web-build.log"; exit 1; }
cp -r frontend/.next/static frontend/.next/standalone/.next/
PORT=3700 HOSTNAME=0.0.0.0 API_URL=http://localhost:8080 node frontend/.next/standalone/server.js > "$work/web.log" 2>&1 &
pids+=("$!")

echo "http://localhost:3700 を開いてください。ログイン: $DEMO_EMAIL / $DEMO_PASSWORD"
wait
