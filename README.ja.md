<div align="center">

<img src="frontend/app/icon.svg" width="80" height="80" alt="">

# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

[English](README.md) | 日本語

</div>

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・Claude API）。ADR（設計判断の記録）と TDD で開発しました。データはすべて、プログラムで生成した架空のものです。

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)**（画面と Go の API は Cloud Run、データは Google Cloud の AlloyDB Express で動いています。しばらくアクセスがないと、最初の表示に数秒かかることがあります）。

下のデモ用アカウントでログインし、文章で質問してください（例: 「直近 4 週の地域別の売上は？」）。質問の例を押したり、「ガイドモード」で選択肢を順に選んだりもできます。

デモ用アカウントは共用なので、入力した質問は、ほかの人にも見えます（個人情報は書かないでください）。

文章の質問と、ガイド（次の質問の候補を含む）は、1 アカウントにつき、それぞれ 1 日 100 回までです。共用のため、全員の合計で数えます。

**デモ用アカウント**（メールアドレス / パスワード）

本部（全店舗が見えます）

```text
demo@example.com
```

```text
StarlightDemo2026
```

店長（新宿店だけが見えます。パスワードは同じです）

```text
manager@example.com
```

| 売上のグラフ | 需要予測 |
|---|---|
| <a href="docs/images/sales.png"><img alt="チャットの画面。「直近 4 週の地域別の売上は？」の質問に、返答文と地域ごとの棒グラフ、根拠が出ている" src="docs/images/sales.png"></a> | <a href="docs/images/forecast.png"><img alt="牛乳の 28 日先までの販売数の予測。実績と予測の折れ線グラフと、当たり具合、根拠" src="docs/images/forecast.png"></a> |

| 表への切り替え | 計算方法の説明 |
|---|---|
| <a href="docs/images/table.png"><img alt="月別・店舗別の売上を、グラフから表に切り替えた画面" src="docs/images/table.png"></a> | <a href="docs/images/calculation.png"><img alt="「どう計算した？」の答え。指標・切り口・期間・データがある期間・データの更新日の一覧" src="docs/images/calculation.png"></a> |

| ガイドの選択肢 | ガイドの結果と次の質問の候補 |
|---|---|
| <a href="docs/images/guide-choices.png"><img alt="ガイドモードで調べている途中。会話に「売上」「店舗別」「分けない」と選んだ行が残り、入力欄の上のパネルで期間を選んでいる" src="docs/images/guide-choices.png"></a> | <a href="docs/images/guide-result.png"><img alt="ガイドで選んだ条件の結果。今月の店舗別の売上を前の月と比べた棒グラフと根拠、その下に次の質問の候補が 3 つ" src="docs/images/guide-result.png"></a> |

## 特徴

- **チャット:** 売上・在庫・顧客について文章で質問すると、返答文とグラフが出ます。グラフは表に切り替えられ、表は並べ替えと CSV での保存ができます。答えには根拠（期間・指標・切り口）が付きます。
- **ガイド:** 何を聞けばよいか分からなくても、「ガイドモード」で、知りたいこと・切り口・期間などを 1 つずつ選ぶと、チャットと同じ結果（グラフ・表・根拠）が出ます。AI は呼びません。
- **次の質問の候補:** 答えの下に、次に聞けること（前の月と比べる・売れ筋を見るなど）を 3 つまで出します。押すと、ガイドと同じく AI を呼ばずに答えます。
- **需要予測:** 商品と店舗ごとの販売数を、28 日先まで答えます（Python の LightGBM）。「7 日前の値をそのまま使う予測」と比べた当たり具合も表示します（[予測の評価](docs/nfr-measurement.md#予測の評価)）。
- **AI の役割:** AI（Claude API）は質問を集計や予測の呼び出しに変えるだけで、数字は API（Go）が DB から取得します。「どう計算した？」と聞くと、集計の条件・データがある期間・更新日が出ます。
- **見える範囲:** 店長には、担当の店舗の数字だけを返します。絞り込みは API がするので、聞き方を変えても、ほかの店舗の数字は出ません。
- **会話の履歴:** 過去の会話は、左の欄に残ります。開くと、そのときの答えがそのまま出て、続けて質問できます。
- **答えられない質問と上限:** データから答えられない質問（競合店・天気など）は、理由つきで断ります。文章の質問の回数・ガイドの回数・AI の費用に、1 日の上限があります。

## 開発方針

**AI 駆動開発（仕様駆動・TDD）です。企画・設計・仕様は自分で決め、コードは AI で生成しました。**

- **企画と設計判断:** [ロードマップ](docs/roadmap.md)を主軸に、企画・ペルソナから技術スタック・テスト・デプロイ構成まで、自分で決めました。
- **AI の活用範囲:** リサーチ、下書き、テストとコードの生成、レビュー。[レビューの指摘](https://github.com/Starlight-Tree/StoreChat/issues?q=is%3Aissue+is%3Aclosed+Review+in%3Atitle)は、すべて直しました。
- **課題と解決:** AI が「先月」などの期間を間違えることがあったため、日付は Go のプログラムで計算するようにしました（[ほかの例](docs/walkthrough.md#ai-が間違えた所)）。

## クイックスタート

Docker が必要です。初めての環境では、`.env` とデータベースを作ってから起動します。

```bash
scripts/init-env.sh
docker compose up -d db
docker compose run --rm --build migrate
docker compose run --rm --build seed
docker compose run --rm --build forecast
docker compose up -d --build
```

<http://localhost:3710> を開き、`.env` の `DEMO_EMAIL` と `DEMO_PASSWORD` でログインします（API は <http://localhost:8710/health>）。`seed` は架空のデータを作って入れるので、数分かかります。2 回目からは `docker compose up -d` だけで起動します。

既定では、本物の AI は呼ばず、決まった質問（[backend/e2e/fakeai/main.go](backend/e2e/fakeai/main.go)）にだけ代役のプログラムが答えます。本物の Claude API を使うときは、`.env` に `ANTHROPIC_API_KEY` と `ANTHROPIC_BASE_URL` を書きます（[.env.example](.env.example)）。

開発は、開発コンテナ（`.devcontainer/`。VS Code の「Reopen in Container」）で行います。中で `scripts/dev.sh` を実行すると、同じ画面が <http://localhost:3700> で動きます。

## 仕組み

```mermaid
flowchart LR
    Q["質問<br/>例: 先月の<br/>店舗別売上"] --> L["AI（Claude）<br/>集計と条件を<br/>選ぶ"]
    L -->|"売上・店舗別・先月"| A{"Go の API<br/>条件を確かめる"}
    G["ガイドモード<br/>（AI なし）"] -->|"選んだ条件"| A
    A -->|"集計できる"| D[("PostgreSQL<br/>数字を集計")]
    A -->|"できない・あいまい"| N["断る・聞き返す"]
    D --> R["グラフ・表・<br/>返答文・根拠"]
```

AI がするのは、用意した集計から 1 つと、その条件を選ぶことだけです。数字と返答文は API が作り、「先月」が何月かも API が決めます。詳しくは、[質問 1 つの流れ](docs/walkthrough.md#質問-1-つの流れ)と[コードツアー](https://starlight-tree.github.io/StoreChat/code-tour/)。

## アーキテクチャ

### ローカル

```mermaid
flowchart LR
    B[ブラウザ] --> F["Next.js<br/>画面<br/>:3710"]
    B -.->|"ログイン"| I["Auth エミュレーター<br/>（ログインの代役）<br/>:9710"]
    F -->|"サーバー側から呼ぶ"| A["Go の API<br/>:8710"]
    A -.->|"ログインの確認"| I
    A --> D[("PostgreSQL 18<br/>ポート非公開")]
    A -->|"質問の解釈"| L["AI の代役<br/>（または Claude API）"]
    M["migrate / seed / forecast<br/>（単発のコンテナ）"] -->|"テーブル・架空のデータ・予測"| D
```

Docker Compose が、データベース・ログインの代役・API・画面を動かします（手順は「クイックスタート」）。API と画面は、本番と同じ Dockerfile から作ります。

### 本番（Google Cloud: Cloud Run と AlloyDB Express）

```mermaid
flowchart LR
    B[ブラウザ] --> F["Next.js<br/>画面（Cloud Run）"]
    B -.->|"ログイン"| I["Identity Platform<br/>（Google・メールとパスワード）"]
    F -->|"サーバー側から呼ぶ"| A["Go の API<br/>（Cloud Run）"]
    A -.->|"ログインの確認"| I
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"質問の解釈"| L["Claude API"]
```

公開中の構成です（手順は [ops/README.md](ops/README.md)）。ブラウザは API を直接呼ばず、画面のサーバー側が呼びます。ログインは、Google の Identity Platform で行います。監視は Cloud Monitoring で、画面と API を 5 分ごとに確かめ、失敗が 10 分続いたらメールで知らせます（[ADR-0011](docs/adr/0011-monitoring.md)）。詳しくは [docs/design-doc.md](docs/design-doc.md)。

## ドキュメント

文書は日本語で、**[ドキュメントサイト](https://starlight-tree.github.io/StoreChat/)** にまとめています。最初のページで、何を作ったかと全体の構成が分かります。

### まず読む

| 文書 | 内容 |
|---|---|
| [docs/roadmap.md](docs/roadmap.md) | ロードマップ（企画から検証までの開発の手順と、段階ごとの合格基準） |
| [コードツアー](https://starlight-tree.github.io/StoreChat/code-tour/) | 質問や予測の依頼が答えになるまでの流れを、実際のコードで追う |
| [API リファレンス](https://starlight-tree.github.io/StoreChat/api/) | 全 API の仕様。「Try it」で、ブラウザから実際に呼び出して試せる |

### 企画・要件

| 文書 | 内容 |
|---|---|
| [docs/plan.md](docs/plan.md) | 企画書 |
| [docs/users.md](docs/users.md) | 利用者と業務（ヒアリング記録、ペルソナ、業務フロー） |
| [docs/prd.md](docs/prd.md) | PRD（何を・なぜ・どこまで作るか） |
| [docs/requirements.md](docs/requirements.md) | 要件定義（機能一覧、非機能要件、受入条件） |

### 設計

| 文書 | 内容 |
|---|---|
| [docs/design-doc.md](docs/design-doc.md) | Design Doc（どう作るか。構成、質問 1 つの流れ、選んだ案と見送った案） |
| [docs/design.md](docs/design.md) | 設計書（ディレクトリ構成、画面、ER 図、DB スキーマ） |
| [docs/data-design.md](docs/data-design.md) | データ設計 |
| [docs/mock/](docs/mock/) | 画面のモック |
| [openapi.yaml](openapi.yaml) | API 仕様（OpenAPI） |
| [docs/adr/](docs/adr/) | ADR（設計判断の記録） |
| [ops/README.md](ops/README.md) | 公開の手順 |
| [AGENTS.md](AGENTS.md) | AI コーディングエージェント向けの規則 |

### 検証・記録

| 文書 | 内容 |
|---|---|
| [docs/nfr-measurement.md](docs/nfr-measurement.md) | 実測と評価（非機能要件の実測、予測の評価） |
| [docs/test-list.md](docs/test-list.md) | テストリスト |
| [docs/design-qa.md](docs/design-qa.md) | デザイン QA の記録（画面の点検、指摘、直したあとの確認） |

## このリポジトリについて

ポートフォリオとして公開している個人開発です。API キーなどの秘密情報は含みません。

## ライセンス

[MIT](LICENSE)。ガイドのアイコンは [Solar Icons](https://www.figma.com/community/file/1166831539721848736)（480 Design、[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)）です。
