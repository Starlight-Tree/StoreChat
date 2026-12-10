# ADR-0004: API の仕様は openapi.yaml だけに書き、型はそこから作る

ステータス: Accepted ｜ 日付: 2026-12-10 ｜ テーマ: API 仕様の正

## 決めたこと

API の仕様（どの URL に何を送ると、何が返るか）は、`openapi.yaml` の 1 か所だけに書く。
画面と API が使う型（データの形の定義）は、このファイルから自動で作る。

```mermaid
flowchart LR
  S["openapi.yaml<br/>（仕様）"] -->|自動で作る| G["Go の型"] --> A["API"]
  S -->|自動で作る| T["TypeScript の型"] --> W["画面"]
```

- 仕様を変えるときは、先に `openapi.yaml` を直す。
- 仕様と合わないコードは、動かす前にエラーになる。

## 理由

画面は TypeScript、API は Go なので、同じ定義を共有できない。
たとえば、API が売上を `sales_amount` で返すのに、画面が `sales` を読むと、エラーにならないまま、何も表示されない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 先にコードを書き、そこから仕様を作る | コードを書くまで仕様が決まらず、テストを先に書けない |
| 仕様は文書だけにして、コードは手で合わせる | ずれても、動かすまで気づけない |
| 画面の型を openapi-typescript で作る | 開発元が、今後は更新しないと告知している |

## 引き換え

- コードより先に、仕様を書く手間がかかる。
- 自動で作ったコードは、手で直せない。直すときは、仕様から直す。
- 画面の型を作る Hey API は、正式版（1.0）の前。版を上げると、直しが出ることがある。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 仕様の形式 | OpenAPI 3.1 |
| Go の型と、Gin の受け口 | oapi-codegen で作る |
| TypeScript の型 | Hey API（`@hey-api/openapi-ts`）で作る。版を固定する |
| 作り直し忘れ | CI で作り直し、差があれば失敗にする |

## 出典

- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)（公式。Gin と OpenAPI 3.1 に対応）
- [Hey API](https://github.com/hey-api/hey-api/tree/main/packages/openapi-ts)（公式）
- [openapi-typescript](https://github.com/openapi-ts/openapi-typescript)（公式。更新終了の告知）
