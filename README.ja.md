<div align="center">

<img src="frontend/app/icon.svg" width="80" height="80" alt="">

# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

[English](README.md) | 日本語

</div>

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・BigQuery・Claude API）。ADR（設計判断の記録）と TDD で開発しました。データは、気温を除いて、プログラムで生成した架空のものです（気温は、出典：気象庁ホームページ（https://www.data.jma.go.jp/stats/etrn/index.php）の観測値を加工して作成。[ADR-0062](docs/adr/0062-weather.md)）。

**[公開中のアプリ](https://storechat-web-s33nbbb4da-an.a.run.app)**（しばらくアクセスがないと、最初の表示に数秒かかります）

下のデモ用アカウントでログインし、文章で質問してください（例: 「直近 4 週の地域別の売上は？」）。

- アカウントは共用です。入力した質問はほかの人にも見えるので、個人情報は書かないでください。
- 質問とガイドは、それぞれ 1 日 100 回までです（全員の合計）。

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
| <a href="docs/images/sales.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/sales-dark.png"><img alt="チャットの画面。「直近 4 週の地域別の売上は？」の質問に、返答文と地域ごとの棒グラフ、根拠が出ている" src="docs/images/sales.png"></picture></a> | <a href="docs/images/forecast.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/forecast-dark.png"><img alt="牛乳の 28 日先までの販売数の予測。実績と予測の折れ線グラフと、当たり具合" src="docs/images/forecast.png"></picture></a> |

| レポート（売上） | レポート（商品の ABC 分析） |
|---|---|
| <a href="docs/images/report-sales.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/report-sales-dark.png"><img alt="月次レポートの売上のページ。売上・客数・客単価と前年比、直近 12 か月と前の年の折れ線グラフ、地域別の表" src="docs/images/report-sales.png"></picture></a> | <a href="docs/images/report-products-abc.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/report-products-abc-dark.png"><img alt="月次レポートの商品のページ。A・B・C ランクごとの商品の数と、売上の大きい順に並べた ABC 分析の表" src="docs/images/report-products-abc.png"></picture></a> |

| ガイドの選択肢 | ガイドの結果と次の質問の候補 |
|---|---|
| <a href="docs/images/guide-choices.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/guide-choices-dark.png"><img alt="ガイドで調べている途中。会話に「売上」「店舗別」「分けない」と選んだ行が残り、入力欄の上のパネルで期間を選んでいる" src="docs/images/guide-choices.png"></picture></a> | <a href="docs/images/guide-result.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/guide-result-dark.png"><img alt="ガイドで選んだ条件の結果。今月の店舗別の売上を前の月と比べた棒グラフと根拠、その下に次の質問の候補が 3 つ" src="docs/images/guide-result.png"></picture></a> |

| 表への切り替え | 計算方法の説明 |
|---|---|
| <a href="docs/images/table.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/table-dark.png"><img alt="月別・店舗別の売上を、グラフから表に切り替えた画面" src="docs/images/table.png"></picture></a> | <a href="docs/images/calculation.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/calculation-dark.png"><img alt="「どう計算した？」の答え。指標・切り口・期間・データがある期間・データの更新日の一覧" src="docs/images/calculation.png"></picture></a> |

## 特徴

- **チャット:** 売上・在庫・顧客を文章で質問すると、グラフと根拠（期間・指標・切り口）つきで答えます。表への切り替え、並べ替え、CSV 保存もできます。
- **ガイド:** 選択肢を順に選ぶだけで、チャットと同じ結果が出ます。答えの下の「次の質問の候補」も同じで、どちらも AI を呼びません。
- **需要予測:** 商品・店舗ごとの販売数を 28 日先まで予測し、当たり具合も表示します（LightGBM。[予測の評価](docs/nfr-measurement.md#予測の評価)）。
- **レポート:** 売上・商品・在庫・会員の来店を、月と店舗を選んで表とグラフで見られ、Excel でも保存できます。数字は、毎日のバッチが BigQuery で集計します（[仕組み](#仕組み)）。
- **AI の役割:** AI は質問に合う集計を選ぶだけで、数字は API が DB から出します（[仕組み](#仕組み)）。「どう計算した？」と聞くと、集計の条件が出ます。
- **見える範囲:** 店長には、担当の店舗の数字だけを返します。聞き方を変えても、ほかの店舗は見えません。
- **会話の履歴:** 過去の会話を開いて、続きから質問できます。
- **断りと上限:** データにない質問（競合店・天気など）は、理由つきで断ります。回数と AI の費用には、1 日の上限があります。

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
docker compose run --rm --build sources
docker compose run --rm --build aggregate
docker compose run --rm --build forecast
docker compose up -d --build
```

<http://localhost:3710> を開き、`.env` の `DEMO_EMAIL` と `DEMO_PASSWORD` でログインします（API は <http://localhost:8710/health>）。`seed` は日付の表を入れます。`sources` は、レジ・在庫・会員・気象のシステムの代わりに、明細をシステムごとのスキーマに入れます（架空の明細と、気象庁の気温）。`aggregate` は、それをアプリの表に写して、BigQuery を使わずに集計します（数分かかります）。2 回目からは `docker compose up -d` だけで起動します。

既定では、本物の AI は呼ばず、決まった質問（[backend/e2e/fakeai/main.go](backend/e2e/fakeai/main.go)）にだけ代役のプログラムが答えます。本物の Claude API を使うときは、`.env` に `ANTHROPIC_API_KEY` と `ANTHROPIC_BASE_URL` を書きます（[.env.example](.env.example)）。

開発は、開発コンテナ（`.devcontainer/`。VS Code の「Reopen in Container」）で行います。中で `scripts/dev.sh` を実行すると、同じ画面が <http://localhost:3700> で動きます。

## 仕組み

```mermaid
flowchart LR
    Q["質問<br/>例: 先月の<br/>店舗別売上"] --> L["AI（Claude）<br/>集計と条件を<br/>選ぶ"]
    L -->|"売上・店舗別・先月"| A{"Go の API<br/>条件を確かめる"}
    G["ガイド<br/>（AI なし）"] -->|"選んだ条件"| A
    A -->|"集計できる"| D[("PostgreSQL<br/>数字を集計")]
    A -->|"できない・あいまい"| N["断る・聞き返す"]
    D --> R["グラフ・表・<br/>返答文・根拠"]
```

AI がするのは、用意した集計から 1 つと、その条件を選ぶことだけです。数字と返答文は API が作り、「先月」が何月かも API が決めます。詳しくは、[質問 1 つの流れ](docs/walkthrough.md#質問-1-つの流れ)と[コードツアー](https://starlight-tree.github.io/StoreChat/code-tour/)。

アプリの DB のデータは、別の流れで毎日作ります。

```mermaid
flowchart LR
    S[("レジ・在庫・<br/>会員・気象の<br/>システムの DB<br/>（代わりの DB）")] -->|"① 変更を写す<br/>（夜だけ）"| W[("BigQuery<br/>② SQL で集計")]
    W -->|"③ 配る"| T[("PostgreSQL<br/>アプリの DB")]
    T --> P["レポート<br/>・チャット"]
```

レジ・在庫・会員・気象のデータは、システムの DB にあります（各システムの代わりの DB）。DB の変更を写すサービス（Datastream。CDC）が、その変更を BigQuery に写します（①。取り出して載せるコードは書かない、zero-ETL の取り込み）。Go のバッチ（Cloud Run のジョブ）が、毎日 0:00 に、止めてある写しを再開し、追いついたら止めます。そのあと、BigQuery の SQL で集計し（②）、アプリの DB に配ります（③）。受け渡しは件数と合計で確かめ、1 つでも違えば失敗にします（[ADR-0047](docs/adr/0047-source-databases-cdc.md)）。

需要予測は、別の Python のプログラムが作ります（[ADR-0012](docs/adr/0012-forecasting.md)）。

```mermaid
flowchart LR
    H[("アプリの DB<br/>商品×店舗の<br/>日ごとの販売数")] --> X["日ごとの入力<br/>4〜7 週前の同じ曜日、<br/>7 日と 28 日の平均、<br/>暦と祝日"]
    X --> M["LightGBM のモデル 1 つで<br/>全部の商品×店舗を学ぶ<br/>（直近 2 年）"]
    M -->|"28 日先まで"| H
```

1 つのモデルが、全部の商品×店舗の系列をまとめて学びます。使う販売数は、予測する日より 28 日以上前のものだけです。そのため、28 日先までのどの日でも、同じ入力がそろいます。簡単な基準（7 日前の値）と比べると、誤差（RMSSE）は約 26% 小さく、6 つの起点のすべてで勝ちました。ほかの方法との比較は、GitHub Actions で流します。比べたのは、統計のモデル、時系列の基盤モデル（TimesFM・Chronos-2）、気温を足す方法です。気温を足しても誤差はほとんど変わらなかったので、予測には使っていません（[評価の結果](docs/eval-results.md)、[ADR-0057](docs/adr/0057-weather.md)、[ADR-0060](docs/adr/0060-forecast-eval-on-actions.md)）。データは架空なので、この数字は方法どうしの比べです。実際の店でどのくらい当たるかを示すものではありません。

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
    M["migrate / seed / sources / aggregate / forecast<br/>（単発のコンテナ）"] -->|"テーブル・架空のデータ・<br/>集計・予測"| D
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
    X[("レジ・在庫・<br/>会員・気象の<br/>システムの DB<br/>（AlloyDB<br/>Express）")] -->|"① 変更を写す<br/>（Datastream）"| Q[("BigQuery<br/>② 集計")]
    Q -->|"③ 配る"| D
    S["Cloud Scheduler<br/>（毎日 0:00）"] --> J["Go のバッチ<br/>（Cloud Run のジョブ）"]
    J -.->|"①〜③ を<br/>動かす"| Q
    R["予測のプログラム<br/>（Python・LightGBM。<br/>手で流す）"] -->|"28 日先までの予測"| D
```

公開中の構成です（手順は [ops/README.md](ops/README.md)）。ブラウザは API を直接呼ばず、画面のサーバー側が呼びます。ログインは、Google の Identity Platform で行います。レポートの数字は、毎日 0:00 にバッチが作ります（[仕組み](#仕組み)）。システムの DB は、レジ・在庫・会員・気象のシステムの代わりの DB で、アプリの DB と同じ AlloyDB にあります。予測は、手元の Docker で `ops/forecast.sh` を流して作り、アプリの DB に入れます。GitHub Actions は、`main` へのプッシュのたびに、CI とイメージの作成を同時に流し、承認のあとに配備します（[ADR-0023](docs/adr/0023-build-images-before-approval.md)）。予測の方法の比較と、質問の評価も、GitHub Actions で流します（[ADR-0060](docs/adr/0060-forecast-eval-on-actions.md)、[ADR-0061](docs/adr/0061-question-evals-on-actions.md)）。監視は Cloud Monitoring で、画面と API を 5 分ごとに確かめ、失敗が 10 分続いたらメールで知らせます（[ADR-0011](docs/adr/0011-monitoring.md)）。詳しくは [docs/design-doc.md](docs/design-doc.md)。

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
