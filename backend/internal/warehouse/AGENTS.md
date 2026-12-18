# warehouse: 日次の集計

DB のデータを、月ごとに分析用の置き場（BigQuery）に写し、中で集計して、結果を DB に戻す。入口は `cmd/batch`。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | 月の型（写す・集計する単位）、仕事（表 × 月）の型、写せる表の一覧（`Tables`）、月の一覧（`Months`）、仕事の作り方（`Plan`）、写す流れ（`Export`）、並行して流す流れ（`ExportAll`）、読む側（`Source`）・載せる側（`Destination`）・期間を尋ねる側（`Spanner`）の interface |
| `postgres/` | 写す元の DB から、表の 1 か月分を CSV にして読み（`Source`）、データがある期間を答える（`Spanner`） |
| `bigquery/` | 写す先の BigQuery に、表の 1 か月分の区切り（`表$YYYYMM`）を CSV で載せる（`Destination`） |

## import

- ほかの機能は、使わない。
- ルートは、子フォルダと、外部の技術（pgx、BigQuery のクライアント）を使わない。子フォルダは、ほかの子フォルダを使わない。
- 子フォルダを作って渡すのは、`cmd/batch`。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- どの仕事も、月の単位で置き換える。同じ月を流し直すと、同じ結果になる。
- BigQuery には、CSV をまとめて載せる（load）。1 行ずつ流し込む方法（有料）は使わない。
- BigQuery の問い合わせには、課金の上限（`MaxBytesBilled`）を付ける。
- 単体テストでは、本物の BigQuery を使わない（偽のサーバーに差し替える）。本物は、本番のジョブで確かめる。

## 変える前に読む

- [ADR-0042](../../../docs/adr/0042-warehouse-batch.md) データを毎日 BigQuery に写して中で集計し、結果を DB に戻して画面で見せる
- [ADR-0032](../../../docs/adr/0032-feature-modules.md) backend を機能ごとに分け、機能のルートに型と規則、実装を依存先ごとの子フォルダに置く
