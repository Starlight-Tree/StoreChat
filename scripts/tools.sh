#!/usr/bin/env bash
# 開発ツール（nix/flake.nix）を入れる・入れ直す（docs/adr/0050-nix-tools.md）。
# 開発コンテナの中と、CI で実行する。版を上げたあとも、これを実行する（コンテナは作り直さない）。
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
# ツールへのリンクを置く場所。CI は、書ける場所を TOOLS_LINK で渡す
link="${TOOLS_LINK:-/nix/var/nix/profiles/storechat}"

nix build "path:$root/nix#default" --out-link "$link"

bin="$link/bin"
for tool in go gofmt node npm npx psql hurl govulncheck air; do
  [ -x "$bin/$tool" ] || { echo "入っていません: $tool" >&2; exit 1; }
done

# go.mod が新しい版を求めても、Go に自分で取りに行かせない（入っている版を、そのまま見る）
go_version="$(cd / && GOTOOLCHAIN=local "$bin/go" env GOVERSION)"
echo "Go          ${go_version#go}"
echo "Node        $("$bin/node" --version | sed 's/^v//')"
echo "npm         $("$bin/npm" --version)"
echo "psql        $("$bin/psql" --version | awk '{print $3}')"
echo "Hurl        $("$bin/hurl" --version | awk 'NR==1{print $2}')"
echo "govulncheck $("$bin/govulncheck" -version | sed -n 's/^Scanner: govulncheck@v\{0,1\}//p')"

# Go の版は、データの作り方に関わる（docs/adr/0006-synthetic-data.md）
want="go$(sed -n 's/^go //p' "$root/backend/go.mod")"
if [ "$go_version" != "$want" ]; then
  echo "Go の版が backend/go.mod と違います（入っているのは ${go_version#go}、go.mod は ${want#go}）" >&2
  exit 1
fi
