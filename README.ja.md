# StoreChat

[English](README.md) | 日本語

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・Claude API）。ADR 駆動と TDD で作ります。

作成中です。ログインして質問すると、返答文・グラフ・表・根拠が出ます。売上・在庫・顧客の集計と、28 日先までの需要予測に答えます。公開中のデモには、まだ予測などを配備していません（月別・店舗別の売上には答えます）。

**[Live demo](https://storechat-web-6mle2qyxsa-an.a.run.app)**（画面と Go の API は Cloud Run、データは Google Cloud の AlloyDB Express で動いています。しばらく使われていないあとの最初のアクセスは、数秒かかることがあります）。デモ用アカウントは共用で、質問は全員で 1 日 30 回までです。

**デモ用アカウント**（メールアドレス / パスワード）

```text
demo@example.com
```

```text
StarlightDemo2026
```

## クイックスタート

開発コンテナ（`.devcontainer/`。VS Code の「Reopen in Container」）の中で実行します。

```bash
scripts/dev.sh
```

<http://localhost:3700> を開き、端末に出るメールアドレスとパスワードでログインします。初回は、架空のデータを作って DB に入れるので数分かかります。環境変数 `ANTHROPIC_API_KEY` が無いと、AI を呼ばず、決まった質問にだけ、用意した答えを返します。

## テスト

| コマンド | 内容 |
|---|---|
| `cd backend && go test ./...` | 単体テスト |
| `cd forecaster && ~/venv-forecaster/bin/python -m pytest` | 予測（Python）の単体テスト |
| `scripts/e2e.sh` | API（Hurl）と画面（Playwright）の E2E。AI は呼ばない |
| `scripts/evals.sh` | 本物の Claude API で、質問の読み取りを採点する（費用がかかる） |

## アーキテクチャ

公開中の構成です（手順は [ops/README.md](ops/README.md)）。

```mermaid
flowchart LR
    B[ブラウザ] --> F["Next.js<br/>画面（Cloud Run）"]
    F -->|"サーバー側から呼ぶ"| A["Go の API<br/>（Cloud Run）"]
    A --> D[("PostgreSQL<br/>AlloyDB Express")]
    A -->|"質問の解釈"| L["Claude API"]
```

ブラウザは API を直接呼ばず、画面のサーバー側が呼びます。Claude API は質問を集計や予測の呼び出しに変えるだけで、数字は API が DB から出します。詳しくは [docs/design.md](docs/design.md)。

## ドキュメント

文書は日本語です。

| 文書 | 内容 |
|---|---|
| [docs/roadmap.md](docs/roadmap.md) | ロードマップとステップ |
| [docs/plan.md](docs/plan.md) | 企画書 |
| [docs/hearing.md](docs/hearing.md) | 公開情報によるヒアリング記録 |
| [docs/persona.md](docs/persona.md) | ペルソナとユーザーシナリオ |
| [docs/flow.md](docs/flow.md) | 業務フロー |
| [docs/requirements.md](docs/requirements.md) | 要件定義（機能一覧、非機能要件、受入条件） |
| [docs/design.md](docs/design.md) | 設計（画面、ER 図、DB スキーマ、構成） |
| [docs/mock/](docs/mock/) | 画面のモック |
| [docs/data-design.md](docs/data-design.md) | データ設計 |
| [docs/adr/](docs/adr/) | ADR（設計判断の記録） |
| [docs/forecast-evaluation.md](docs/forecast-evaluation.md) | 予測の評価（ベースラインとの比較） |
| [openapi.yaml](openapi.yaml) | API 仕様（OpenAPI） |
| [docs/test-list.md](docs/test-list.md) | テストリスト |
| [ops/README.md](ops/README.md) | 公開の手順 |
| [AGENTS.md](AGENTS.md) | AI コーディングエージェント向けの規則 |

## このリポジトリについて

ポートフォリオとして公開している個人開発です。コードとテストは AI コーディングエージェントが書き、要件・ADR・テストが正しいかは人が確かめます（[ADR-0001](docs/adr/0001-development-approach.md)）。秘密情報と本番の資格情報は含みません。

## ライセンス

[MIT](LICENSE)
