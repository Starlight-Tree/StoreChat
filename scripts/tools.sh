#!/usr/bin/env bash
# 開発ツール（nix/flake.nix と、firebase-tools）を入れる・入れ直す（docs/adr/0050-nix-tools.md）。
# 開発コンテナの中と、CI で実行する。版を上げたあとも、これを実行する（コンテナは作り直さない）。
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
# ツールへのリンクを置く場所。CI は、書ける場所を TOOLS_LINK で渡す
link="${TOOLS_LINK:-/nix/var/nix/profiles/storechat}"

nix build "path:$root/nix#default" --out-link "$link"

bin="$link/bin"
# postgres・initdb・pg_ctl は、テストの間だけ動かす DB（scripts/with-test-services.sh。docs/adr/0085-test-services-per-run.md）
for tool in go gofmt node npm npx psql postgres initdb pg_ctl hurl govulncheck air; do
  [ -x "$bin/$tool" ] || { echo "入っていません: $tool" >&2; exit 1; }
done

# Auth エミュレーター（firebase-tools）。開発コンテナで、テストの間だけ動かす（docs/adr/0085-test-services-per-run.md）。
# Nix の npm は -g の置き場に書けないので、置き場を指定して入れる。版は、.devcontainer/test-auth/Dockerfile と
# .github/actions/auth-emulator/action.yml にそろえる。CI は、使うジョブだけが、そのアクションで入れる
firebase_version=16.0.1
firebase_dir=/home/vscode/firebase-tools
firebase_installed() {
  "$bin/node" -p "require('$firebase_dir/node_modules/firebase-tools/package.json').version" 2> /dev/null || true
}
if [ -z "${CI:-}" ] && [ "$(firebase_installed)" != "$firebase_version" ]; then
  PATH="$bin:$PATH" npm install --prefix "$firebase_dir" --no-audit --no-fund "firebase-tools@$firebase_version"
fi

# go.mod が新しい版を求めても、Go に自分で取りに行かせない（入っている版を、そのまま見る）
go_version="$(cd / && GOTOOLCHAIN=local "$bin/go" env GOVERSION)"
echo "Go          ${go_version#go}"
echo "Node        $("$bin/node" --version | sed 's/^v//')"
echo "npm         $("$bin/npm" --version)"
echo "psql        $("$bin/psql" --version | awk '{print $3}')"
echo "Hurl        $("$bin/hurl" --version | awk 'NR==1{print $2}')"
echo "govulncheck $("$bin/govulncheck" -version | sed -n 's/^Scanner: govulncheck@v\{0,1\}//p')"
[ -n "${CI:-}" ] || echo "Firebase    $(firebase_installed)"

# Go の版は、データの作り方に関わる（docs/adr/0006-synthetic-data.md）
want="go$(sed -n 's/^go //p' "$root/backend/go.mod")"
if [ "$go_version" != "$want" ]; then
  echo "Go の版が backend/go.mod と違います（入っているのは ${go_version#go}、go.mod は ${want#go}）" >&2
  exit 1
fi
