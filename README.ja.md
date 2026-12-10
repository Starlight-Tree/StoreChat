# StoreChat

[English](README.md) | 日本語

店長と本部の分析担当が、店舗の売上・在庫・顧客について日本語のチャットで質問し、根拠つきの答えと需要予測を得る Web アプリです（Next.js・Go の REST API・PostgreSQL・Claude API）。ADR 駆動と TDD で作ります。作成中で、今あるのは文書と API 仕様だけです。

## アーキテクチャ

設計した構成です（まだ実装していません）。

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
| [docs/adr/INDEX.md](docs/adr/INDEX.md) | ADR（設計判断の記録）の一覧 |
| [openapi.yaml](openapi.yaml) | API 仕様（OpenAPI） |
| [docs/test-list.md](docs/test-list.md) | テストリスト |
| [AGENTS.md](AGENTS.md) | AI コーディングエージェント向けの規則 |

## このリポジトリについて

ポートフォリオとして公開している個人開発です。コードとテストは AI コーディングエージェントが書き、要件・ADR・テストが正しいかは人が確かめます（[ADR-0001](docs/adr/0001-development-approach.md)）。秘密情報と本番の資格情報は含みません。

## ライセンス

[MIT](LICENSE)
