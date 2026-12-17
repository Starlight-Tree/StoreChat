# StoreChat

[![CI](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml/badge.svg)](https://github.com/Starlight-Tree/StoreChat/actions/workflows/ci.yml)

[English](README.md) | 日本語

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・Claude API）。ADR 駆動と TDD で作ります。データは、すべて合成した架空のものです。

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)**（画面と Go の API は Cloud Run、データは Google Cloud の AlloyDB Express で動いています。しばらく使われていないあとの最初のアクセスは、数秒かかることがあります）。

下のデモ用アカウントでログインし、文章で聞くか（例: 「直近 4 週の地域別の売上は？」）、質問の例を押すか、「ガイドモード」で選択肢を順に選びます。

デモ用アカウントは共用なので、入力した質問は、ほかの人にも見えます（個人情報は書かないでください）。

文章の質問と、ガイド（次の質問の候補を含む）は、それぞれアカウントごとに 1 日 100 回までで、使う人全員の合計で数えます。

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
- **需要予測:** 商品と店舗ごとの販売数を、28 日先まで答えます（Python の LightGBM）。7 日前の値をそのまま使う予測と比べた、当たり具合も出ます（[予測の評価](docs/nfr-measurement.md#予測の評価)）。
- **AI の役割:** AI（Claude API）は質問を集計や予測の呼び出しに変えるだけで、数字は API（Go）が DB から出します。「どう計算した？」と聞くと、集計の条件・データがある期間・更新日が出ます。
- **見える範囲:** 店長には、担当の店舗の数字だけを返します。絞り込みは API がするので、聞き方を変えても、ほかの店舗の数字は出ません。
- **会話の履歴:** 過去の会話は、左の欄に残ります。開くと、そのときの答えがそのまま出て、続けて質問できます。
- **断る質問と上限:** データにない質問（競合店・天気など）は、理由つきで断ります。文章の質問の回数・ガイドの回数・AI の費用に、1 日の上限があります。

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

<http://localhost:3710> を開き、`.env` の `DEMO_EMAIL` と `DEMO_PASSWORD` でログインします（API は <http://localhost:8710/health>）。`seed` は架空のデータを作って入れるので、数分かかります。2 回目からは `docker compose up -d` だけです。

既定では、AI を呼びません。決まった質問（[backend/e2e/fakeai/main.go](backend/e2e/fakeai/main.go)）にだけ答えます。本物の Claude API を使うときは、`.env` に `ANTHROPIC_API_KEY` と `ANTHROPIC_BASE_URL` を書きます（[.env.example](.env.example)）。

開発は、開発コンテナ（`.devcontainer/`。VS Code の「Reopen in Container」）で行います。中で `scripts/dev.sh` を流すと、同じ画面が <http://localhost:3700> で動きます。

## アーキテクチャ

### ローカル

```mermaid
flowchart LR
    B[ブラウザ] --> F["Next.js<br/>画面<br/>:3710"]
    F -->|"サーバー側から呼ぶ"| A["Go の API<br/>:8710"]
    A --> D[("PostgreSQL 18<br/>ポート非公開")]
    A -->|"質問の解釈"| L["偽の AI<br/>（または Claude API）"]
    M["migrate / seed / forecast<br/>（単発のコンテナ）"] -->|"表・架空のデータ・予測"| D
```

Docker Compose が、データベース・API・画面を動かします（手順は「クイックスタート」）。API と画面は、本番と同じ Dockerfile から作ります。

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

文書は日本語です。[ドキュメントサイト](https://starlight-tree.github.io/StoreChat/)でも読めます（[API 仕様](https://starlight-tree.github.io/StoreChat/api/)）。API は、本番の [`/docs`](https://storechat-api-6mle2qyxsa-an.a.run.app/docs) で、ブラウザから試し打ちできます。

### まず読む

| 文書 | 内容 |
|---|---|
| [docs/walkthrough.md](docs/walkthrough.md) | 何を作り、どう動き、どう確かめたかの 1 ページ |
| [コードツアー](https://starlight-tree.github.io/StoreChat/code-tour/) | 質問と予測が答えになるまでを、実際のコードと一緒に読む |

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
| [docs/design-doc.md](docs/design-doc.md) | Design Doc（どう作るか。構成、質問 1 つの流れ、選んだ案と捨てた案） |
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
| [docs/roadmap.md](docs/roadmap.md) | ロードマップとステップ |

## このリポジトリについて

ポートフォリオとして公開している個人開発です。秘密情報と本番の資格情報は含みません。

### AI との協働

**自分で企画し、設計と仕様を決め、AI に実装させました。** 主軸は[ロードマップ](docs/roadmap.md)で、開発方針（スペック駆動・ADR・TDD）、技術スタック、工程、ステップごとの完了条件、品質ゲートをここに決めました。進み具合の管理と完了の判定も、自分でしています。

**自分で判断した所**

AI に調べさせ、案を出させたうえで、次のことを決めました。文書とモックは 1 つずつレビューして直させ、仕上げてから実装に進みました。

| 工程 | 決めたこと | 文書 |
|---|---|---|
| 企画 | どんなアプリで、誰のどんな困りごとを解決するか | [企画書](docs/plan.md)、[ペルソナ](docs/users.md) |
| 要件定義 | どんな機能を作り、何を作らないか | [PRD](docs/prd.md)、[機能一覧](docs/requirements.md) |
| 画面 | 画面のデザインと操作 | [モック](docs/mock/) |
| 設計 | 全体の構成、データ、API、ログインの方式（鍵とパスワードを自分で持たずに済む Identity Platform） | [設計書](docs/design.md)、[ADR](docs/adr/) |
| テスト | 何をもって正しいとするか | [テストリスト](docs/test-list.md) |
| 公開 | Cloud Run と AlloyDB の構成、承認してから配備する流れ、監視 | [公開の手順](ops/README.md) |

**AI に任せた所**

- **相談相手:** 企画から公開の構成までの、リサーチ、案出し、下書き。
- **実装:** 決めた仕様に沿ったテストとコードの作成（規則は [AGENTS.md](AGENTS.md)）。
- **レビュー:** コードと画面の点検と、指摘出し。指摘は [Issue](https://github.com/Starlight-Tree/StoreChat/issues) にし、どれを直すかは自分で決めました。

**つまずいた点と解決**

- **AI の読み取りの精度:** 質問を正しく読み取れた割合が 85% で、基準の 90% に届きませんでした。「先月」などを AI に日付へ直させず、集計の条件を必ず全部出させるようにしました。今は 39 問すべて正解しています。
- **数字の見せ方:** データが 1 か月分しかない年を、1 年分の売上のように見せていました。テストを先に足し、期間をデータがある範囲に切り詰めました（[#40](https://github.com/Starlight-Tree/StoreChat/issues/40)）。

## ライセンス

[MIT](LICENSE)

ガイドのアイコンは、480 Design の [Solar Icons](https://www.figma.com/community/file/1166831539721848736) の「owl-linear」です（[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)）。
