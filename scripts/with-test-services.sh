#!/usr/bin/env bash
# テスト用の DB と Auth エミュレーターを、コマンドの間だけ動かす（docs/adr/0085-test-services-per-run.md）。
# 開発コンテナの中で実行する: scripts/with-test-services.sh <コマンド...>
#   例: cd backend && ../scripts/with-test-services.sh go test ./...
# 一時の PostgreSQL と Auth エミュレーターを起動し、接続先（TEST_DATABASE_URL と TEST_FIREBASE_AUTH_EMULATOR_HOST）を、
# コマンドにだけ渡す。コマンドが終わるか、止められる（Ctrl+C など）と、両方を止めて、置き場を消す。終了コードは、コマンドのもの。
# scripts/e2e.sh は、自分でここを通る。CI は通らない（ワークフローが用意する）。
set -euo pipefail

if [ "$#" = 0 ]; then
  echo "使い方: scripts/with-test-services.sh <コマンド...>" >&2
  exit 2
fi

# firebase-tools は、scripts/tools.sh が入れる
firebase=/home/vscode/firebase-tools/node_modules/.bin/firebase
if [ ! -x "$firebase" ]; then
  echo "firebase-tools が入っていません。scripts/tools.sh を実行してください。" >&2
  exit 1
fi
project="${IDENTITY_PLATFORM_PROJECT_ID:-storechat-test}"

work="$(mktemp -d "${TMPDIR:-/tmp}/storechat-test-services.XXXXXX")"
command_pid=""
emulator_pid=""

# running は、子のプロセスが動いているかを返す。終わった子は、wait するまで Z（ゾンビ）で残るので、状態を見る。
running() {
  case "$(ps -o stat= -p "$1" 2> /dev/null)" in "" | Z*) return 1 ;; esac
}

# stop_group は、プロセスグループを止める。5 秒待っても先頭のプロセスが終わらなければ、強制終了する。
stop_group() {
  local pid="$1"
  kill -TERM -- "-$pid" 2> /dev/null || true
  for _ in $(seq 50); do
    running "$pid" || break
    sleep 0.1
  done
  kill -KILL -- "-$pid" 2> /dev/null || true
  wait "$pid" 2> /dev/null || true
}

cleanup() {
  trap '' HUP INT TERM # 片付けの途中では、止めさせない
  [ -z "$command_pid" ] || stop_group "$command_pid"
  [ -z "$emulator_pid" ] || stop_group "$emulator_pid"
  if [ -f "$work/db/postmaster.pid" ]; then
    pg_ctl -D "$work/db" -m immediate -w -t 10 stop > /dev/null 2>&1 || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

# free_port は、使われていない番号を、決まった番号から順に探す。
# ふだんは同じ番号になるので、接続先が変わらず、go test は前の結果を使い回せる。
free_port() {
  local port="$1"
  while (exec 3<> "/dev/tcp/127.0.0.1/$port") 2> /dev/null; do
    port=$((port + 1))
  done
  echo "$port"
}

# 番号を選んでから待ち受けが始まるまでは、ほかの実行を待たせる（同じ番号を選ばせない）
exec 9> /tmp/storechat-test-services.lock
flock 9
db_port="$(free_port 15432)"
auth_port="$(free_port 19099)"

# Auth エミュレーター。起動に数秒かかるので先に始めて、その間に DB を用意する。別のプロセスグループで動かす
mkdir "$work/auth"
printf '{"emulators":{"auth":{"host":"127.0.0.1","port":%d},"ui":{"enabled":false}}}' "$auth_port" > "$work/auth/firebase.json"
(
  cd "$work/auth"
  trap - INT QUIT
  exec setsid "$firebase" emulators:start --only auth --project "$project" > "$work/auth.log" 2>&1 9>&-
) &
emulator_pid=$!

# 一時の PostgreSQL。中身は使い捨てなので、ディスクへの書き出しを待たない。
# 時刻（UTC）と文字の並び（文字コードの順）は、前のテスト用の DB と同じにする
initdb -D "$work/db" -U storechat -A trust --no-sync --no-instructions --locale=C.UTF-8 -E UTF8 > "$work/db.log" 2>&1 || {
  cat "$work/db.log" >&2
  exit 1
}
cat >> "$work/db/postgresql.conf" << EOF
listen_addresses = '127.0.0.1'
port = $db_port
unix_socket_directories = '$work'
timezone = 'UTC'
fsync = off
synchronous_commit = off
full_page_writes = off
EOF
pg_ctl -D "$work/db" -l "$work/db.log" -w -t 30 start > /dev/null 9>&- || {
  cat "$work/db.log" >&2
  exit 1
}
psql "postgres://storechat@127.0.0.1:$db_port/postgres?sslmode=disable" -q -v ON_ERROR_STOP=1 -c "CREATE DATABASE storechat_test"

# エミュレーターが応じるまで待つ（30 秒まで）
ready=""
for _ in $(seq 150); do
  if curl -sf -o /dev/null "http://127.0.0.1:$auth_port/emulator/v1/projects/$project/config"; then
    ready=1
    break
  fi
  running "$emulator_pid" || break # 起動に失敗して、終わっている
  sleep 0.2
done
if [ -z "$ready" ]; then
  echo "Auth エミュレーターが起動しませんでした。" >&2
  cat "$work/auth.log" >&2
  exit 1
fi
exec 9>&- # ここからは、ほかの実行も番号を選べる

# コマンドは、別のプロセスグループで動かす（止められたときに、その子のプロセスごと止めるため）。
# 背景で動かすと、bash が SIGINT を無視させ、標準入力を閉じるので、どちらも元に戻す
(
  trap - INT QUIT
  TEST_DATABASE_URL="postgres://storechat@127.0.0.1:$db_port/storechat_test?sslmode=disable" \
    TEST_FIREBASE_AUTH_EMULATOR_HOST="127.0.0.1:$auth_port" \
    WITH_TEST_SERVICES=1 \
    exec setsid "$@"
) <&0 &
command_pid=$!
status=0
wait "$command_pid" || status=$?
command_pid=""
exit "$status"
