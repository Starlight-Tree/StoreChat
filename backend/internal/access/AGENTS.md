# access: 見られる店舗

ログインした人が見られる店舗を、`context` で運ぶ。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | 担当の店舗の型と、`Limit`・`Limited`・`StoreID`。子フォルダはない |

## import

- ほかの機能は使わない。ほかの機能は、このルートを使ってよい（`usage` は使わない）。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- データを読む経路は、SQL を実行する前に、必ずここの制限を見る。
- 要求の `context` を作り直すと、制限が消える。`context.Background()` に差し替えない。

## 変える前に読む

- [ADR-0014](../../../docs/adr/0014-roles.md) 店長には担当の店舗だけを集計し、絞り込みは API がする
