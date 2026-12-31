<div align="center">

<img src="frontend/app/icon.svg" width="80" height="80" alt="">

# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

[English](README.md) | 日本語

</div>

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・BigQuery・Claude API）。ADR（設計判断の記録）と TDD で開発しました。舞台は、架空の食品スーパー「ほしのきマート」（10 店舗）です。データは、気温を除いて、プログラムで生成した架空のものです（気温の出典は「[ライセンス](#ライセンス)」）。

**[公開中のアプリ](https://storechat-web-s33nbbb4da-an.a.run.app)**（しばらくアクセスがないと、最初の表示に数秒かかります）

下のデモ用アカウントでログインし、文章で質問してください（例: 「直近 4 週の地域別の売上は？」）。

- アカウントは共用です。入力した質問はほかの人にも見えるので、個人情報は書かないでください。
- 質問は 1 日 100 回、ガイドは 1 日 200 回までです（全員の合計）。

**デモ用アカウント**（メールアドレス / パスワード）

本部（全店舗が見えます）

```text
admin@example.com
```

```text
StarlightDemo2026
```

店長（新宿店だけが見えます。パスワードは同じです）

```text
manager@example.com
```

| ホーム（まとめ・追っている指標・要対応） |
|---|
| <a href="docs/images/home.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/home-dark.png"><img alt="最初の画面。まとめと質問の列、先に発注したい 3 商品、質問の欄、売上の推移のグラフ、客数・客単価・欠品リスクの指標、店舗別の売上、カテゴリ別の売上の構成のドーナツ、要対応の一覧" src="docs/images/home.png"></picture></a> |

| 質問の答え（右のパネル） | 在庫の推移 |
|---|---|
| <a href="docs/images/sales.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/sales-dark.png"><img alt="ホームの右のパネルに答えが出た画面。「直近 4 週の地域別の売上は？」の質問に、返答文、地域ごとの棒グラフ、根拠、次の質問の候補が並び、左にはホームの数字が残っている" src="docs/images/sales.png"></picture></a> | <a href="docs/images/stock.png"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/images/stock-dark.png"><img alt="名古屋栄店の歯ブラシの在庫の推移。直近 28 日の在庫・入荷・販売実績と、発注点・安全在庫の線、12/1 に在庫が切れる予測のグラフ。上に欠品リスクと不足数、下に店舗ごとの比較の表" src="docs/images/stock.png"></picture></a> |

## 特徴

- **ホーム:** 前の年から大きく変わった指標と、在庫が切れそうな商品を、開いてすぐ見られます。「なぜ？」を押すと、その質問がすぐに送られ、答えが出ます。
- **チャット:** 売上・在庫・顧客を文章で質問すると、グラフと根拠（期間・指標・切り口）つきで答えます。表への切り替え、並べ替え、CSV 保存もできます。
- **ガイド:** 選択肢を順に選ぶだけで、チャットと同じ結果が出ます。答えの下の「次の質問の候補」も同じで、どちらも AI を呼びません。
- **需要予測:** 商品・店舗ごとの販売数を 28 日先まで予測し、当たり具合も表示します（LightGBM。[予測の評価](docs/nfr-measurement.md#予測の評価)）。
- **レポート:** 売上・商品・在庫・会員の来店を、月と店舗を選んで表とグラフで見られ、Excel でも保存できます。数字は、毎日のバッチが BigQuery で集計します（[仕組み](#仕組み)）。
- **AI の役割:** AI は質問に合う集計を選ぶだけで、数字は API が DB から出します（[仕組み](#仕組み)）。「どう計算した？」と聞くと、集計の条件が出ます。
- **用意していない集計:** 用意した集計で答えられない質問は、BigQuery の会話型分析が SQL を書いて調べます（本部だけ。1 日 30 回まで）。答えには「確かめていない答え」の印と、使った SQL・期間が付きます。「調べた質問」のページで SQL を採用すると、次からの似た質問はその SQL で調べ、「確かめ済み」と出します（[ADR-0072](docs/adr/0072-bigquery-fallback.md)・[ADR-0075](docs/adr/0075-adopted-queries.md)）。
- **見える範囲:** 店長には、担当の店舗の数字だけを返します。聞き方を変えても、ほかの店舗は見えません。
- **会話の履歴:** 過去の会話を開いて、続きから質問できます。
- **断りと上限:** データにない質問（競合店の売上など）は、理由つきで断ります。回数と AI の費用には、1 日の上限があります。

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
    A -->|"集計を用意して<br/>いない（本部）"| E["BigQuery の<br/>会話型分析<br/>SQL を書いて調べる"]
    E --> U["確かめていない<br/>答え"]
    D --> R["グラフ・表・<br/>返答文・根拠"]
```

用意した集計で答えるとき、AI がするのは、集計を 1 つと、その条件を選ぶことだけです。数字と返答文は API が作り、「先月」が何月かも API が決めます。詳しくは、[質問 1 つの流れ](docs/walkthrough.md#質問-1-つの流れ)と[コードツアー](https://starlight-tree.github.io/StoreChat/code-tour/)。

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
    H[("アプリの DB")] -->|"直近 2 年の販売数"| M["LightGBM<br/>曜日・最近の売れ方・<br/>祝日から学ぶ"]
    M -->|"28 日先までの予測"| H
```

過去の販売数から、商品×店舗ごとに、28 日先までの日ごとの販売数を予測します。「7 日前と同じ」とする簡単な予測と比べて、誤差は約 26% 小さくなりました。統計のモデルと時系列の基盤モデル（TimesFM・Chronos-2）は LightGBM に届かず、気温を足しても誤差はほとんど変わらなかったので、今の形にしています（[評価の結果](docs/eval-results.md)）。データは架空なので、実際の店での精度を示す数字ではありません。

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
    A -->|"用意していない<br/>集計の質問"| E["BigQuery の<br/>会話型分析"]
    E -->|"SQL を流す<br/>（読むだけ）"| Q
    X[("レジ・在庫・<br/>会員・気象の<br/>システムの DB<br/>（AlloyDB<br/>Express）")] -->|"① 変更を写す<br/>（Datastream）"| Q[("BigQuery<br/>② 集計")]
    Q -->|"③ 配る"| D
    S["Cloud Scheduler<br/>（毎日 0:00）"] --> W["Workflows"]
    W -->|"1 番目"| G["前の日の架空の<br/>データを足す<br/>（Cloud Run のジョブ）"]
    G --> X
    W -->|"2 番目"| J["Go のバッチ<br/>（Cloud Run のジョブ）"]
    J -.->|"①〜③ を<br/>動かす"| Q
    W -->|"3 番目"| R["予測のプログラム<br/>（Python・LightGBM。<br/>Cloud Run のジョブ）"]
    R -->|"28 日先までの予測"| D
```

公開中の構成です（手順は [ops/README.md](ops/README.md)。詳しくは [docs/design-doc.md](docs/design-doc.md)）。

- **画面と API:** ブラウザは API を直接呼ばず、画面のサーバー側が呼びます。ログインは Google の Identity Platform です。
- **データ:** レポートの数字は、毎日 0:00 にバッチが作ります（[仕組み](#仕組み)）。システムの DB は、レジ・在庫・会員・気象のシステムの代わりの DB で、アプリの DB と同じ AlloyDB にあります。バッチの前に、前の日の分の架空のデータを毎日足すので、画面の数字も毎日進みます（[ADR-0090](docs/adr/0090-daily-synthetic-data.md)）。
- **予測:** 毎日のバッチが成功したら、続けて Cloud Run のジョブが作り、アプリの DB に入れます（[ADR-0089](docs/adr/0089-forecast-after-batch.md)）。
- **CI と配備:** GitHub Actions が、`main` へのプッシュのたびに CI とイメージの作成を同時に流し、承認のあとに配備します（[ADR-0023](docs/adr/0023-build-images-before-approval.md)）。予測の方法の比較と質問の評価も、ここで流します（[ADR-0060](docs/adr/0060-forecast-eval-on-actions.md)、[ADR-0061](docs/adr/0061-question-evals-on-actions.md)）。
- **監視:** Cloud Monitoring が、画面と API を 5 分ごとに確かめ、失敗が 10 分続いたらメールで知らせます（[ADR-0011](docs/adr/0011-monitoring.md)）。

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
| [CLAUDE.md](CLAUDE.md) | AI コーディングエージェント向けの規則 |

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

気温のデータは、出典：気象庁ホームページ（https://www.data.jma.go.jp/stats/etrn/index.php）の観測値を加工して作成しました（[ADR-0062](docs/adr/0062-weather.md)）。
