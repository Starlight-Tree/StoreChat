# ADR-0050: 開発ツールの版は、Nix の 1 つのファイルで固定し、開発コンテナと CI が同じものを入れる

ステータス: Accepted（テストの間だけ動かす DB と Auth エミュレーターの道具は、[ADR-0085](0085-test-services-per-run.md) で足した） ｜ 日付: 2026-12-21 ｜ テーマ: 開発環境

## 決めたこと

Go・Node（npm）・psql・Hurl・govulncheck は、Nix で入れる。版は、`nix/flake.lock` が固定する。
開発コンテナと CI は、同じ `nix/flake.nix` から入れる。

- 開発コンテナの土台は、今の Debian のまま。Nix は、その中に入れる。ホストの Mac には入れない。
- 版を上げるときは、`nix/flake.lock` を更新して、`scripts/tools.sh` を実行する。コンテナは作り直さない。
- 本番のイメージ（`backend/Dockerfile`・`frontend/Dockerfile`・`forecaster/Dockerfile`）は、変えない。

| ツール | 入れる前の版 | Nix の版（2026-12-21 に試した） | Nix で入れるか |
|---|---|---|---|
| Go | 1.26.12 | 1.26.12 | 入れる |
| Node、npm | 24.23.0、11.21.3（CI は「24」とだけ指定） | 24.22.3、11.19.1 | 入れる |
| psql | 17.12（DB は 18） | 18.7 | 入れる |
| Hurl | 8.1.0 | 8.1.0 | 入れる |
| govulncheck | 1.11.0 | 1.11.0 | 入れる |
| Python と、pip で入れるライブラリ | 3.13.5（CI は 3.12） | 3.13.18 | 入れない |
| Playwright の Chromium | 1.65.2 | 1.65.2 | 入れない |
| Terraform（CI だけ） | 1.17.2 | 1.17.3 | 入れない |

Python は、Nix に入れない代わりに、CI の版を 3.13 にそろえる（`actions/setup-python`）。本番の `python:3.13-slim` と、開発コンテナの 3.13 に合う。

## 理由

- 版を書く場所が分かれている。Hurl は、Dockerfile と `ci.yml` の 2 か所に、版と SHA-256 がある。Node は、どちらも「24」までで、細かい版は決まっていない。
- `apt-get` で入れた psql は 17 で、DB の 18 より古い。
- ツールの版を上げるたびに、開発コンテナを作り直している。作り直すと、確認用の画面（3700）と API（8080）が止まる。

## Nix に入れないものと、その理由

| ツール | 理由 |
|---|---|
| Python と、pip で入れるライブラリ | Nix の Python では、pip で入れた numpy が `libstdc++.so.6` を見つけられず、読み込みに失敗した（試した結果）。環境変数 `LD_LIBRARY_PATH` を渡せば動く。ただ、Python を呼ぶ全部の場所に渡す必要がある。コンテナ全体に渡すと、Playwright の Chromium が Nix のライブラリを読んで、壊れるおそれがある |
| Playwright の Chromium | npm の `@playwright/test` と、ぴったり同じ版でないと動かない。今は両方 1.65.2 だが、Nix に入れると、片方だけを上げられなくなる |
| Terraform | Nix の版は 1.17.3 で、今の 1.17.2 と違う。ライセンスの都合で、ビルド済みが配られず、ソースからのビルドになる（試した結果）。使うのは配備のワークフローだけで、開発コンテナには入っていない |

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今のまま（Dockerfile と `ci.yml` に版を書く） | 上の「理由」の 3 つが残る |
| mise | 入れるのは軽い。ただ、psql のような、言語の実行環境でない道具は、同じ形で固定できない |
| devbox | 中身は Nix で、設定を JSON で書ける。ただ、入れるツールは 5 つで、`flake.nix` は 20 行ほど。間に道具を 1 つ足すほどの量でない |
| flake を使わない固定（nixpkgs の版と SHA-256 を、式に直接書く） | 実験的でない機能だけで済む。ただ、版を上げるたびに、SHA-256 を手で書き換える |
| ホストの Mac にも Nix を入れる | Mac の設定が変わる。開発は、開発コンテナの中だけで足りる |
| 開発コンテナをやめて、Nix だけにする | DB・ログインの代役・Playwright・VS Code の連携を、作り直すことになる |

## 引き換え

- flake は、Nix の「実験的な機能」の扱いのまま（2026-10 の時点）。広く使われているが、書き方が変わることがありうる。
- ツールの版は、nixpkgs の 1 つの時点でまとめて決まる。Go だけを上げたいときも、ほかのツールが一緒に動くことがある。上げたあとは、`scripts/tools.sh` が出す版の一覧を見る。
- Go の版を書く場所は、減らない（`backend/go.mod`・`backend/Dockerfile`・`backend/e2e/fakeai/Dockerfile`・`nix/flake.lock`）。Go の版は、データの作り方に関わる（[ADR-0006](0006-synthetic-data.md)）。`scripts/tools.sh` と CI が、`go.mod` と同じ版かを確かめる。
- Node の細かい版は、本番のイメージ（`node:24-slim`）と、そろわない。本番は、ビルドした時点の最新の 24 になる。
- Nix の取得物は、ボリューム `nix-store`（`/nix`）に置く。大きさは約 1.1 GB。初めての取得は 2〜3 分かかる。2 回目からは約 2 秒（試した結果）。
- Nix 本体の版（Dockerfile の `NIX_VERSION`）を上げたときは、ボリューム `nix-store` を消して作り直す。古いボリュームには、新しい Nix が入らない。
- CI は、ツールを入れる手順が変わる。入れる前の所要（約 3 分 47 秒）より長くなったら、キャッシュの形を見直す。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | `nix/flake.nix` と `nix/flake.lock`。リポジトリの直下に置かない（直下に置くと、Nix が、リポジトリ全体を自分の置き場に写す） |
| 対応する環境 | `aarch64-linux`（開発コンテナ）と `x86_64-linux`（CI） |
| 開発コンテナ | Dockerfile が、公式のインストーラーで Nix を入れる（1 人用。版と SHA-256 で照合）。Go と Node の写し・`apt-get` の psql・Hurl の deb は、やめる。Python・Playwright・フォントは、今のまま |
| 入れる・入れ直す | `scripts/tools.sh`。`nix/flake.nix` のツールへのリンクを `/nix/var/nix/profiles/storechat` に置き、版の一覧を出す。入っていないツールがあるか、Go の版が `backend/go.mod` と違えば、失敗する。`post-create.sh` が、最初に 1 回実行する。開発コンテナでは、Auth エミュレーター（firebase-tools）も、npm で入れる（[ADR-0085](0085-test-services-per-run.md)） |
| PATH | `/nix/var/nix/profiles/storechat/bin`。Dockerfile の `ENV` と、`/etc/profile.d/` の両方に書く（ログインシェルは、`ENV` の PATH を上書きする） |
| 版を上げる | 開発コンテナで `nix flake update --flake path:nix` → `scripts/tools.sh` → テスト → `nix/flake.lock` をコミット |
| CI | `ci.yml` の 2 つのジョブが、Nix を入れ、同じ flake からツールを入れる。`setup-go`・`setup-node`・Hurl の deb の手順は、やめる。Go と npm のキャッシュは、`actions/cache` で続ける。Nix の npm は `-g` の置き場が書き込めない場所になるので、firebase-tools は置き場を指定して入れる。アクションは、コミットの SHA で固定する |
| 脆弱性の検査 | govulncheck を、`ci.yml`（プッシュのとき）と `govulncheck.yml`（毎日）で流す |
| ライブラリの更新 | 版を上げるプルリクエストは、自動では受け取らない。脆弱性のあるライブラリは、GitHub の警告（Dependabot alerts）で知る |
| 変えないもの | `deploy.yml`・`infra.yml`・`docs.yml`、本番のイメージ |
