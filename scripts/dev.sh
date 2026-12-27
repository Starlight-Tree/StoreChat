#!/usr/bin/env bash
# 手元で画面を動かす。開発コンテナの中で実行する: scripts/dev.sh → http://localhost:3700（止めるときは Ctrl+C）
# 初回は、データと予測を作って DB に入れる（数分かかる）。2 回目からは、データを作る道具が変わっていなければ、作り直さない
# （変わっていれば、最後の月だけを入れ直して集計する。BigQuery は使わない）。作り直すときは、RELOAD_DATA=1 を付ける。
# Claude API のキー（ANTHROPIC_API_KEY）があれば Claude を使う。無くて Gemini の無料キーがあれば Gemini を使う。
# Gemini のキーは STORECHAT_GEMINI_API_KEY（開発コンテナでは、.env の GEMINI_API_KEY がこの名前で入る。docs/adr/0036-gemini-local.md）。
# どちらも無ければ、決まった質問にだけ答える偽の AI を使う。
#
# scripts/dev.sh watch は、直した所だけを入れ替える（docs/adr/0076-dev-watch.md）。Go を保存すると、Air がビルドして API を入れ替え、
# 画面を保存すると、next dev が反映する。DB の表・seed・予測を変えたときは、起動し直す。
# 引数なしは、本番と同じビルド。見た目を変えたコミットの前の確認と、画面写真は、引数なしで起動して見る。
set -euo pipefail
cd "$(dirname "$0")/.."
mode="${1:-}"
case "$mode" in
  "" | watch) ;;
  *)
    echo "使い方: scripts/dev.sh [watch]" >&2
    exit 2
    ;;
esac
# Gemini のキーは API にだけ渡す。ほかの手順（migrate・seed・予測・build）に引き継がせないよう、先に抜いておく
gemini_key="${STORECHAT_GEMINI_API_KEY:-}"
unset STORECHAT_GEMINI_API_KEY GEMINI_API_KEY

random() { head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c "$1"; }
export DEMO_EMAIL="${DEMO_EMAIL:-admin@example.com}"
export DEMO_NAME="${DEMO_NAME:-Admin}"
# 調べた質問を採用できる人（docs/adr/0075-adopted-queries.md）。手元の「Google でログイン」の人も入れる
export EXPLORATION_REVIEWERS="${EXPLORATION_REVIEWERS:-$DEMO_EMAIL,google-local@example.com}"
export DEMO_PASSWORD="${DEMO_PASSWORD:-$(random 12)}" # 指定しなければ、起動のたびに変わる

work="$(mktemp -d)"
pids=()
groups=() # watch の Air と next dev、並行のビルド。子のプロセスも残さないよう、プロセスグループごと止める
cleanup() {
  for pid in "${pids[@]:-}"; do
    [ -n "$pid" ] && kill "$pid" 2>/dev/null || true
  done
  for pid in "${groups[@]:-}"; do
    [ -n "$pid" ] && kill -- "-$pid" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

# 画面と API のビルドは、DB を使わない。DB の準備と並行で進める（watch のときは、Air と next dev が自分でビルドする）
if [ "$mode" != watch ]; then
  (cd frontend && NEXT_TELEMETRY_DISABLED=1 exec setsid npx next build > "$work/web-build.log" 2>&1) &
  web_build=$!
  (cd backend && exec setsid go build -o "$work/api" ./cmd/api) &
  api_build=$!
  groups=("$web_build" "$api_build")
fi

# DB の準備の道具を、まとめてビルドする。Git の印を付けない（-buildvcs=false）のは、同じコードなら、いつも同じ中身にするため
mkdir "$work/bin"
(cd backend && go build -buildvcs=false -o "$work/bin/" ./cmd/migrate ./cmd/seed ./cmd/sources ./cmd/batch ./e2e/fakeai)
tool() { (cd backend && "$work/bin/$1" "${@:2}"); }
tool migrate

free=1 # AI の費用がかからないか
if [ -n "${ANTHROPIC_API_KEY:-}" ]; then
  free=""
  echo "本物の Claude API を使います（質問ごとに費用がかかります）。"
  gemini_key=""
elif [ -n "$gemini_key" ]; then
  echo "Gemini の無料枠を使います。送った内容は Google が製品の改善に使うので、個人情報は打たないでください。"
else
  echo "AI のキーがないので、偽の AI を使います。答えるのは、backend/e2e/fakeai/main.go にある質問だけです。"
  PORT=18099 "$work/bin/fakeai" > "$work/fakeai.log" 2>&1 &
  pids+=("$!")
  export ANTHROPIC_BASE_URL=http://localhost:18099 ANTHROPIC_API_KEY=dev-dummy-key
fi
# 費用がかからないときは、1 日の利用の上限（質問・費用・ガイド）を実質なしにする（docs/adr/0036-gemini-local.md）
if [ -n "$free" ]; then
  export CHAT_DAILY_QUESTIONS="${CHAT_DAILY_QUESTIONS:-1000000}" CHAT_DAILY_YEN="${CHAT_DAILY_YEN:-1000000}"
  export GUIDE_DAILY_ANSWERS="${GUIDE_DAILY_ANSWERS:-1000000}" GUIDE_DAILY_ANSWERS_OVERALL="${GUIDE_DAILY_ANSWERS_OVERALL:-1000000}"
fi
# start は、API と画面を起動する。
start() {
  if [ "$mode" = watch ]; then
    # Air が backend/ の .go を見張り、ビルドして API を入れ替える（設定は scripts/air.toml）。ビルドのエラーと API のログは、ここに出る。
    # ビルドには、Gemini のキーを渡さない。デバッグ情報（-w）と Git の印（-buildvcs）を付けないのは、リンクを速くするため（半分ほどになる）
    (
      cd backend
      provider=claude
      if [ -n "$gemini_key" ]; then
        provider=gemini
        export GEMINI_API_KEY="$gemini_key"
      fi
      AI_PROVIDER="$provider" PORT=8080 exec setsid air -c ../scripts/air.toml --tmp_dir "$work/air" \
        --build.cmd "env -u GEMINI_API_KEY go build -buildvcs=false -ldflags=-w -o $work/api ./cmd/api" --build.entrypoint "$work/api"
    ) &
    groups+=("$!")
    (cd frontend && NEXT_TELEMETRY_DISABLED=1 API_URL=http://localhost:8080 exec setsid npx next dev -p 3700 -H 0.0.0.0) &
    groups+=("$!")
    unset gemini_key
    return
  fi
  wait "$api_build"
  wait "$web_build" || {
    cat "$work/web-build.log"
    exit 1
  }
  groups=() # ビルドは終わった
  if [ -n "$gemini_key" ]; then
    AI_PROVIDER=gemini GEMINI_API_KEY="$gemini_key" PORT=8080 "$work/api" > "$work/api.log" 2>&1 &
  else
    AI_PROVIDER=claude PORT=8080 "$work/api" > "$work/api.log" 2>&1 &
  fi
  pids+=("$!")
  unset gemini_key
  cp -r frontend/.next/static frontend/.next/standalone/.next/
  cp -r frontend/public frontend/.next/standalone/ # 画像など。写さないと 404 になる
  PORT=3700 HOSTNAME=0.0.0.0 API_URL=http://localhost:8080 node frontend/.next/standalone/server.js > "$work/web.log" 2>&1 &
  pids+=("$!")
}
# watch のときは、DB の準備を待たずに起動する（migrate は済んでいる）。Air の最初のビルドが、準備と並行で進む
if [ "$mode" = watch ]; then
  start
fi

# システムの代わりに、データを元の DB（同じ DB の、システムの名前のスキーマ）に入れ、アプリの表に写して集計する
# （docs/adr/0047-source-databases-cdc.md）。データを作る道具（migrate・sources・batch）が、前に入れたときと同じ中身なら、
# 作り直さない（docs/adr/0076-dev-watch.md）。入れたときの道具の指紋は、DB のコメントに置く。DB を作り直すと、指紋も消える
tool seed
db="$(psql "$DATABASE_URL" -tAc "SELECT current_database()")"
mark="dev data $(cat "$work/bin/migrate" "$work/bin/sources" "$work/bin/batch" | sha256sum | cut -d' ' -f1)"
loaded="$(psql "$DATABASE_URL" -tAc "SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = current_database()")"
# 全部の月を入れるのは 1 分以上かかるので、もう入っていれば、最後の月だけにする
latest="$(psql "$DATABASE_URL" -tAc "SELECT '-latest' WHERE EXISTS (SELECT 1 FROM sales_daily) AND EXISTS (SELECT 1 FROM agg_store_month)")"
if [ "${RELOAD_DATA:-}" = 1 ] || [ "$loaded" != "$mark" ] || [ -z "$latest" ]; then
  # 途中で止まったときに「入れた」ことにならないよう、先に指紋を消す
  psql "$DATABASE_URL" -qc "COMMENT ON DATABASE \"$db\" IS NULL"
  SOURCE_DATABASE_URL="$DATABASE_URL" tool sources -database
  SOURCE_DATABASE_URL="$DATABASE_URL" tool batch local ${latest:+"$latest"}
  psql "$DATABASE_URL" -qc "COMMENT ON DATABASE \"$db\" IS '$mark'"
else
  echo "データは、前に入れたときのままです。作り直しません（作り直すときは、RELOAD_DATA=1 を付けて起動する）。"
fi
# 利用者は、店舗が入った後に作る
tool seed -users-only
# 予測がなければ作る（約 1 分）
(cd forecaster && /home/vscode/venv-forecaster/bin/python run.py)
if [ "$mode" != watch ]; then
  start
fi

echo "http://localhost:3700 を開いてください。ログイン: $DEMO_EMAIL / $DEMO_PASSWORD"
[ "$mode" != watch ] || echo "Go と画面は、保存すると入れ替わります。DB の表・seed・予測を変えたときは、起動し直してください。"
wait
