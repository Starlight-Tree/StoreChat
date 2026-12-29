#!/usr/bin/env bash
# E2E を流す。開発コンテナの中で実行する: scripts/e2e.sh [api|web]（省くと両方）
# 画面の spec を絞るときは、後ろに書く: scripts/e2e.sh web guide.spec.ts（直している間は、触れた spec だけ。全件はプッシュの前に 1 回）
# API（と画面）を起動して、Hurl と Playwright を流し、起動したものを止める。
set -euo pipefail
cd "$(dirname "$0")/.."

# テスト用の DB と Auth エミュレーターは、流す間だけ動かす（docs/adr/0085-test-services-per-run.md）。
# 入口を通して、自分を呼び直す。CI は、ワークフローが用意したものを使う
if [ -z "${CI:-}" ] && [ -z "${WITH_TEST_SERVICES:-}" ]; then
  exec scripts/with-test-services.sh scripts/e2e.sh "$@"
fi

suite="${1:-all}"
shift || true # 残りは、画面のテストに渡す

# テスト用の Auth エミュレーターがあれば、API・Hurl・画面をそちらに向け、流す前に利用者を消す（画面の利用者は消さない。ADR-0029）
if [ -n "${TEST_FIREBASE_AUTH_EMULATOR_HOST:-}" ]; then
  export FIREBASE_AUTH_EMULATOR_HOST="$TEST_FIREBASE_AUTH_EMULATOR_HOST"
  curl -sSf -o /dev/null -X DELETE "http://$FIREBASE_AUTH_EMULATOR_HOST/emulator/v1/projects/$IDENTITY_PLATFORM_PROJECT_ID/accounts"
fi
# E2E のブラウザーは開発コンテナの中で動くので、ホストのブラウザー向けの値（localhost）は使わない
unset AUTH_EMULATOR_HOST_BROWSER

api_port=18080
web_port=13000
ai_port=18090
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

random() { head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "$1"; }

wait_for() { # URL が応答するまで待つ（状態コードは問わない）
  curl -s -o /dev/null --retry 100 --retry-delay 0 --retry-max-time 30 --retry-connrefused "$1"
}

export E2E_EMAIL=admin@example.com
export E2E_NAME="E2E 本部"
E2E_PASSWORD="$(random 20)"
export E2E_PASSWORD

# E2E 用の DB を、毎回作り直す。テスト用の DB サーバー（手元は、流す間だけ動く一時の PostgreSQL）の中に作る
e2e_db=storechat_e2e
e2e_url="$(printf '%s' "$TEST_DATABASE_URL" | sed "s|/storechat_test|/$e2e_db|")"
psql "$TEST_DATABASE_URL" -q -v ON_ERROR_STOP=1 \
  -c "DROP DATABASE IF EXISTS $e2e_db WITH (FORCE)" \
  -c "CREATE DATABASE $e2e_db"
(cd backend && DATABASE_URL="$e2e_url" go run ./cmd/migrate 2>/dev/null)
psql "$e2e_url" -q -v ON_ERROR_STOP=1 -f backend/e2e/fixture.sql
psql "$e2e_url" -q -v ON_ERROR_STOP=1 -f backend/e2e/aggregates.sql
(cd backend && DATABASE_URL="$e2e_url" DEMO_EMAIL="$E2E_EMAIL" DEMO_PASSWORD="$E2E_PASSWORD" DEMO_NAME="$E2E_NAME" \
  go run ./cmd/seed -users-only 2>/dev/null)
# 利用上限を使い切るテストの、専用のユーザー。ほかのテストは、同じユーザーで合わせて 100 回を超えて質問するので、
# E2E の上限を question_limit 回に上げる。このユーザーには、残りが 100 回になるだけの記録を、前もって入れる（docs/adr/0009-usage-limits.md）
question_limit=1000
limit_email=limit@example.com
(cd backend && DATABASE_URL="$e2e_url" DEMO_EMAIL="$limit_email" DEMO_PASSWORD="$E2E_PASSWORD" \
  go run ./cmd/seed -users-only 2>/dev/null)
psql "$e2e_url" -q -v ON_ERROR_STOP=1 -v email="$limit_email" -v n="$((question_limit - 100))" <<'SQL'
INSERT INTO question_logs (user_id, question, outcome)
SELECT user_id, '質問', 'answered' FROM users, generate_series(1, :n) WHERE email = :'email';
SQL
# ガイドの回数の上限を使い切るテストの、専用のユーザー。E2E の上限（guide_limit 回）の分の記録を、前もって入れる（docs/adr/0028-guide-daily-limit.md）
guide_limit=1000
guide_limit_email=guide-limit@example.com
(cd backend && DATABASE_URL="$e2e_url" DEMO_EMAIL="$guide_limit_email" DEMO_PASSWORD="$E2E_PASSWORD" \
  go run ./cmd/seed -users-only 2>/dev/null)
psql "$e2e_url" -q -v ON_ERROR_STOP=1 -v email="$guide_limit_email" -v n="$guide_limit" <<'SQL'
INSERT INTO question_logs (user_id, question, outcome, via)
SELECT user_id, 'ガイド', 'answered', 'guide' FROM users, generate_series(1, :n) WHERE email = :'email';
SQL
# 新宿店の店長（docs/adr/0014-roles.md）
export E2E_MANAGER_EMAIL=manager@example.com
(cd backend && DATABASE_URL="$e2e_url" MANAGER_EMAIL="$E2E_MANAGER_EMAIL" MANAGER_PASSWORD="$E2E_PASSWORD" MANAGER_STORE_ID=1 \
  go run ./cmd/seed -users-only 2>/dev/null)

# AI は呼ばず、決まった返事をする偽の Claude API と、偽の会話型分析（docs/adr/0072-bigquery-fallback.md）に差し替える
(cd backend && go build -o "$work/fakeai" ./e2e/fakeai && go build -o "$work/api" ./cmd/api)
PORT="$ai_port" "$work/fakeai" > "$work/fakeai.log" 2>&1 &
pids+=("$!")
# E2E は 1 分に 60 回を超えてログインするので、全体のログインの上限を上げる（docs/adr/0025-login-global-limit.md）
# ガイドも、同じユーザーで何度も使うので、回数の上限（1 人・全体）を上げる（docs/adr/0028-guide-daily-limit.md、docs/adr/0030-open-google-login.md）
PORT="$api_port" AI_PROVIDER=claude DATABASE_URL="$e2e_url" LOGIN_OVERALL_PER_MINUTE=1000 CHAT_DAILY_QUESTIONS="$question_limit" GUIDE_DAILY_ANSWERS="$guide_limit" GUIDE_DAILY_ANSWERS_OVERALL=10000 \
  ANTHROPIC_BASE_URL="http://localhost:$ai_port" ANTHROPIC_API_KEY=e2e-dummy-key ANTHROPIC_MODEL=claude-opus-5-5 \
  DATA_AGENT=projects/e2e/locations/asia-northeast1/dataAgents/storechat DATA_AGENT_BASE_URL="http://localhost:$ai_port" EXPLORE_DAILY_ANSWERS=1000 EXPLORATION_REVIEWERS="$E2E_EMAIL" \
  "$work/api" > "$work/api.log" 2>&1 &
pids+=("$!")
wait_for "http://localhost:$api_port/"

status=0
if [ "$suite" = all ] || [ "$suite" = api ]; then
  hurl --test --jobs 1 \
    --variable base_url="http://localhost:$api_port" \
    --variable auth_emulator_url="http://$FIREBASE_AUTH_EMULATOR_HOST" \
    --variable email="$E2E_EMAIL" \
    --variable limit_email="$limit_email" \
    --variable guide_limit_email="$guide_limit_email" \
    --variable manager_email="$E2E_MANAGER_EMAIL" \
    --secret password="$E2E_PASSWORD" \
    backend/e2e/*.hurl || status=1
fi

if [ "$suite" = all ] || [ "$suite" = web ]; then
  (cd frontend && NEXT_TELEMETRY_DISABLED=1 npx next build > "$work/web-build.log" 2>&1) || { cat "$work/web-build.log"; exit 1; }
  cp -r frontend/.next/static frontend/.next/standalone/.next/
  PORT="$web_port" HOSTNAME=127.0.0.1 API_URL="http://localhost:$api_port" \
    node frontend/.next/standalone/server.js > "$work/web.log" 2>&1 &
  pids+=("$!")
  wait_for "http://localhost:$web_port/"
  (cd frontend && E2E_BASE_URL="http://localhost:$web_port" npx playwright test "$@") || status=1
fi

if [ "$status" != 0 ]; then
  echo "--- API のログ（末尾）" >&2
  tail -n 20 "$work/api.log" >&2
fi
exit "$status"
