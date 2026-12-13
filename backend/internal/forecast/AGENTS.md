# forecast: 予測

作ってある予測と、当たり具合を返す。予測を作るのは、repo の `forecaster/`。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | 問いと結果の型、当たり具合を測る期間 |
| `postgres/` | 予測の読み出し |
| `http/` | `/forecasts` の入口 |

## import

- ほかの機能は、`access` のルートだけ使える。
- ルートは、子フォルダを使わない。子フォルダは、ほかの子フォルダを使わない。
- `http/api` と `httpkit` を使うのは、`http/` だけ。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- API は予測を計算しない。DB から読む。
- 店長の制限（`access`）を守る。
- 入口（`http/`）は、`openapi.yaml` から作った返事の型を返し、最初に `httpkit.RequestContext` で要求の `context` を取り出す。想定外の失敗は `error` のまま返す（500 になり、理由はログにだけ出る）。

## 変える前に読む

- [ADR-0012](../../../docs/adr/0012-forecasting.md) 予測は Python の LightGBM でまとめて作り、API は DB から読んで返す
- [ADR-0014](../../../docs/adr/0014-roles.md) 店長には担当の店舗だけを集計し、絞り込みは API がする
