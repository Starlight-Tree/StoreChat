# ADR-0042: データを毎日 BigQuery に写して中で集計し、結果を DB に戻して画面で見せる

ステータス: Accepted（置き場のプロジェクトは [ADR-0043](0043-portfolio-project.md) で、データの向きと確かめ方は [ADR-0046](0046-source-systems.md) で置き換え。用意した集計で答えられない質問だけ、[ADR-0072](0072-bigquery-fallback.md) で変えた） ｜ 日付: 2026-12-18（2026-12-19 に、手元の集計テーブルの作り方を、2026-12-25 に、毎日の範囲に前の月を追記） ｜ テーマ: 集計の基盤 ｜ 要件: D-16

## 決めたこと

売上・在庫・来店のデータを、1 日 1 回、分析用の置き場（BigQuery）に写す。集計は BigQuery の中で行い、結果を DB に戻す。画面は、DB に戻した集計を読んで、集計のページと Excel のファイルを出す。写す・集計する・戻すは、Go のバッチが並行に流す。

```mermaid
flowchart LR
  D[("DB<br/>PostgreSQL")] -->|"① 写す"| R[("BigQuery<br/>明細")]
  R -->|"② 集計する"| M[("BigQuery<br/>集計")]
  M -->|"③ 戻す"| T[("DB の<br/>集計テーブル")]
  T --> A["API（Go）"] --> W["画面<br/>集計のページ・Excel"]
```

| 段 | すること | 並行に流す単位 |
|---|---|---|
| ① 写す | DB の行を月ごとに読み、BigQuery の同じ月の分を置き換える。店舗・商品の一覧は、丸ごと置き換える | テーブル × 月 |
| ② 集計する | BigQuery の SQL で月ごとに集計し、結果を BigQuery に置く（集計の表）。同じ月の分は置き換える | 集計 × 月 |
| ③ 戻す | 集計の表を読み、DB の集計テーブルの同じ月の分を置き換える | 読むのは集計 × 月。書くのは 1 本に集める |

- BigQuery に置いた集計の結果を「集計の表」、DB に戻したものを「集計テーブル」と書く。
- 正のデータは DB のまま。BigQuery は読み取り用の写しで、ログインや質問の記録には使わない（[ADR-0003](0003-database.md) の「DB は PostgreSQL」は変えない）。チャットの集計も、今のまま DB を読む。
- どの段も、月の単位で置き換える。途中で失敗しても、同じ月を流し直せば同じ結果になる。
- 画面は BigQuery を直接読まない。BigQuery の集計の表は、SQL や BI ツールから読める置き場になる（本部の分析担当の道具。[利用者](../users.md)）。
- 並行に流す数は変えられる。1・2・4・8 のときの所要時間を測り、[実測](../nfr-measurement.md)に載せる。

## 理由

- 本部の分析担当は、CSV を取り出して Excel で集計している（[利用者](../users.md)）。決まった集計を毎日作っておき、Excel で落とせれば、その手作業が要らなくなる。
- Google は、BigQuery では、データを先に載せてから中で変換する進め方（ELT）を、ほとんどの利用者に勧めている。集計を BigQuery の SQL にしたのは、このため。
- 集計の結果を業務の DB に戻す形は「リバース ETL」と呼ばれ、Google も AlloyDB を戻し先に挙げている。画面が DB を読めば、画面を開いた回数で BigQuery の費用が増えない（N-04）。予測と同じ形にもなる（先に作って DB に置き、API は読むだけ。[ADR-0012](0012-forecasting.md)）。
- BigQuery から AlloyDB へ書き出す機能は、Enterprise 以上のエディションだけで、従量課金（オンデマンド）では使えない。だから、戻す所は Go で書く。
- まとめて載せる方法（load ジョブ）は無料。保存は月 10 GiB、問い合わせは月 1 TiB まで無料。明細は約 568 万行で、この中に収まる見込み（大きさは、載せてから測る）。
- 月ごとの仕事は、互いに関係がなく、時間の大半は DB と BigQuery の返事待ち。上限を決めて並べれば、待ち時間が重なる分だけ早く終わる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 明細を Go に読み出して、Go で合計する | BigQuery の中でできる集計を、全行を読み出して外でやり直すことになる。Google の勧める進め方と逆 |
| 集計の結果を BigQuery だけに置き、画面が毎回問い合わせる | 画面を開くたびに問い合わせの費用がかかる。API の読む先が 2 つになる |
| BigQuery の書き出しの機能（`EXPORT DATA`）で DB に戻す | 上のとおり、従量課金では使えない |
| DB の変更を、自動で BigQuery に流し続ける（Datastream） | データは固定で、増えない。常に動く仕組みが 1 つ増える |
| 写さずに、BigQuery から DB を直接読む（連携クエリ） | 集計のたびに、アプリの DB を読みに行く。明細が BigQuery に残らない |
| 集計の SQL を、専用の道具（Dataform・dbt）で管理する | 集計は数本。SQL を Go のコードに置けば、テストと配備が今のまま（ADR-0003 と同じ置き方） |
| 集計のページを、BI ツール（Looker Studio）で作る | ログインと、店長は担当の店舗だけ（[ADR-0014](0014-roles.md)）を、アプリの外でもう一度作ることになる |

## 引き換え

- 今の量（約 568 万行）は、PostgreSQL だけでも集計できる。BigQuery を足すのは、量のためではなく、分析の道具から読める置き場と、ほかのアプリのデータも集められる先を作るため。
- 集計のページの値は、最大 1 日遅れる。データは固定なので、毎日流しても結果は変わらない。
- 集計の SQL が、PostgreSQL（チャット）と BigQuery（バッチ）の 2 つになる。同じ問いに同じ数字を返すことを、突き合わせて確かめる。
- BigQuery の本物は、手元とテストでは使わない。単体テストは偽物で流し、本物は本番のジョブで確かめる。
- 手元の集計のページの値は、BigQuery を通らない（DB で直接集計した値）。BigQuery の集計と同じ値になることは、本番の毎日の突き合わせで確かめる。
- 並行にして早くなるのは、返事待ちの分だけ。並行の数は、DB につなげる数までしか上げられない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | GCP プロジェクト `mixsim-app`、東京（`asia-northeast1`）。データセットは、明細 `storechat_raw` と集計 `storechat_mart`。表は月で区切る（パーティション） |
| Go の場所 | 機能 `backend/internal/warehouse`。ルートに仕事の型と並べ方、子フォルダに `postgres` と `bigquery`。入口は `backend/cmd/batch`。import の規則（[ADR-0032](0032-feature-modules.md)）に足し、ほかの機能は import しない |
| 動かし方 | Cloud Run のジョブ `storechat-batch`（イメージは API と同じ）。Cloud Scheduler が 1 日 1 回、ジョブを実行する API を呼ぶ |
| 毎日の範囲 | データがある期間の最後の月と、その前の月（`run -latest -lookback 1`。2026-12-25 に、最後の月だけから変更）。月をまたいで遅れて届いたデータを拾うため。2 か月より前に届いた分は、全期間を流すまで入らない。全期間は、手で流す（最初の 1 回と、所要時間を測るとき） |
| ① 写す | 行を CSV にして load ジョブで載せ、その月の分（`表$YYYYMM`）を上書きする。1 行ずつ流し込む方法（有料）は使わない |
| ② 集計する | SQL は Go のコードに書き、値は別に渡す（ADR-0003 と同じ）。問い合わせごとに、課金の上限（`MaxBytesBilled`）を付ける |
| ③ 戻す | 月ごとに、1 つのトランザクションで置き換える。DB に書くのは 1 本の goroutine で、読む側の結果をチャネルで受け取る |
| 並行 | 同時に流す数に上限を付ける（`errgroup` の `SetLimit`。既定は 4 で、置いた値）。1 つ失敗したら残りを止め、ジョブを失敗で終える。`go test -race` で確かめる |
| 権限 | ジョブ専用のサービスアカウント。BigQuery は、ジョブの実行（プロジェクト）と、2 つのデータセットの編集だけ。DB は、今の接続（`storechat-database-url`） |
| 画面 | 集計のページと Excel は、API が DB の集計テーブルを読んで返す（置き場は `analytics`）。店長には担当の店舗だけ。Excel のファイルは API が作る。CSV 保存（C-11）は残す |
| 足す依存 | BigQuery の Go クライアント（`cloud.google.com/go/bigquery`）、`golang.org/x/sync/errgroup`、Excel を書く excelize |
| 確かめ方 | DB で直接集計した値と、DB の集計テーブルの値が一致する |
| 手元 | 開発コンテナとクイックスタートでは、BigQuery を使わない。`batch local` が、DB で直接集計した値（確かめ方の、正しい値）を、③ 戻すと同じ流れで集計テーブルに入れる。`scripts/dev.sh` と、クイックスタートの `aggregate` が流す |

## 出典

- [Introduction to loading, transforming, and exporting data](https://docs.cloud.google.com/bigquery/docs/load-transform-export-intro)（公式。ELT を勧める。結果を外の DB に戻すリバース ETL と、その戻し先）
- [Export data to AlloyDB (reverse ETL)](https://docs.cloud.google.com/bigquery/docs/export-to-alloydb)（公式。Enterprise 以上のエディションだけ。オンデマンドは対象外）
- [BigQuery pricing](https://cloud.google.com/bigquery/pricing)（公式。load は無料。保存 10 GiB と問い合わせ 1 TiB まで無料）
- [Managing partitioned table data](https://docs.cloud.google.com/bigquery/docs/managing-partitioned-table-data)（公式。月の区切りを `表$YYYYMM` で指す）
- [dbt: lookback](https://docs.getdbt.com/reference/resource-configs/lookback)（公式。遅れて届くデータのために、前の区切りも流し直す。既定は 1 つ前まで）
- [Quotas and limits](https://docs.cloud.google.com/bigquery/quotas)（公式。load は 1 つの表に 1 日 1,500 回まで）
- [Estimate and control costs](https://docs.cloud.google.com/bigquery/docs/best-practices-costs)（公式。問い合わせの課金の上限）
- [BigQuery IAM roles](https://docs.cloud.google.com/bigquery/docs/access-control)（公式。ジョブの実行はプロジェクト、編集はデータセットに付ける）
- [Execute jobs on a schedule](https://docs.cloud.google.com/run/docs/execute/jobs-on-schedule)（公式。Cloud Scheduler から Cloud Run のジョブを実行する）
- [Cloud Scheduler pricing](https://cloud.google.com/scheduler/pricing)（公式。請求先アカウントごとに 3 本まで無料。超えると 1 本 月 $0.10）
- [cloud.google.com/go/bigquery](https://pkg.go.dev/cloud.google.com/go/bigquery)（公式。`NewReaderSource`・`WriteTruncate`・`MaxBytesBilled`）
- [errgroup](https://pkg.go.dev/golang.org/x/sync/errgroup)（公式。`SetLimit` で同時に動く数を絞る）
- [Go Concurrency Patterns: Pipelines and cancellation](https://go.dev/blog/pipelines)（Go 公式ブログ。並べて流して 1 本に集める形と、途中で止める方法）
- [Datastream: PostgreSQL sources](https://docs.cloud.google.com/datastream/docs/sources-postgresql)、[AlloyDB federated queries](https://docs.cloud.google.com/bigquery/docs/alloydb-federated-queries)（公式。選ばなかった案）
- [excelize](https://github.com/qax-os/excelize)（BSD 3-Clause。大きな表を少しずつ書く API がある）
