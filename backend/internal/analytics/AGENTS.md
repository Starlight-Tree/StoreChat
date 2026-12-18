# analytics: 集計

売上・順位・在庫・欠品・客単価・リピート率。集計のページ（月ごとの集計と Excel）。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | 問いと結果の型、期間と指定の規則、集計のページの指標の計算 |
| `postgres/` | 集計の SQL、集計テーブル（`agg_*`）の読み出し |
| `http/` | `/sales`・`/inventory`・`/customers`・`/reports/monthly`・`/reports/monthly/excel` の入口 |

## import

- ほかの機能は、`access` のルートだけ使える。
- ルートは、子フォルダを使わない。子フォルダは、ほかの子フォルダを使わない。
- `http/api` と `httpkit` を使うのは、`http/` だけ。Excel を書く excelize も、`http/` だけが使う。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- SQL は先に用意したものだけを使う。AI や利用者の文から SQL を組み立てない。
- 店長の制限（`access`）は、SQL の条件に入れる。
- 売上の集計の結果が 5,000 行を超えるときは、答えない。
- 入口（`http/`）は、`openapi.yaml` から作った返事の型を返し、最初に `httpkit.RequestContext` で要求の `context` を取り出す。想定外の失敗は `error` のまま返す（500 になり、理由はログにだけ出る）。

## 変える前に読む

- [ADR-0003](../../../docs/adr/0003-database.md) 集計の SQL は先に用意し、AI には書かせない
- [ADR-0014](../../../docs/adr/0014-roles.md) 店長には担当の店舗だけを集計し、絞り込みは API がする
- [ADR-0024](../../../docs/adr/0024-result-row-limit.md) 売上の集計は、結果が 5,000 行を超えるときは、答えずに、期間か分け方を絞るよう伝える
- [ADR-0042](../../../docs/adr/0042-warehouse-batch.md) 集計のページと Excel は、日次のバッチが入れた集計テーブルを読む。割り算の値は、足し算できる数から読むときに出す
