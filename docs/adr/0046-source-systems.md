# ADR-0046: データの出どころを、レジ・在庫・会員のシステムから受け取るファイルにし、BigQuery に載せて集計してからアプリの DB に配る

ステータス: Superseded（[ADR-0047](0047-source-databases-cdc.md) で置き換え） ｜ 日付: 2026-12-20 ｜ テーマ: 集計の基盤 ｜ 要件: D-16・D-17

[ADR-0042](0042-warehouse-batch.md) の、データの向き（アプリの DB から写して、同じ DB に戻す）と、確かめ方（DB で直接集計した値と、毎日突き合わせる）を置き換える。BigQuery の中で集計すること、load job で載せること、並行の流し方、画面が BigQuery を直接読まないことは変えない。

## 決めたこと

レジ・在庫・会員のシステムのデータは、明細のファイル（CSV）で受け取り、置き場（Cloud Storage）に集める。レジは、API で CSV の作成を依頼して受け取る。在庫と会員は、システムが置き場にファイルを置く。毎日のバッチは、置き場のファイルを BigQuery に載せ、中で合わせて集計して、アプリの DB に配る。チャットと集計のページは、今と同じく、アプリの DB だけを読む。

```mermaid
flowchart LR
  P["レジ<br/>（API）"] -->|"⓪ 依頼して<br/>受け取る"| S[("置き場<br/>Cloud Storage")]
  I["在庫"] -->|"ファイルを置く"| S
  M["会員"] -->|"ファイルを置く"| S
  S -->|"① 載せる"| B[("BigQuery<br/>システムごとの明細")]
  B -->|"② 合わせて<br/>集計する"| G[("BigQuery<br/>集計")]
  G -->|"③ 配る"| A[("アプリの DB")]
  B -->|"③ 配る"| A
  A --> C["チャット"]
  A --> W["集計のページ・Excel"]
```

### 受け取り方

| システム | 受け取り方 | 月ごとのファイル | 丸ごとのファイル（一覧） |
|---|---|---|---|
| レジ（`pos`） | バッチが、レジの API に CSV の作成を依頼し、出来たファイルを受け取って、置き場に置く | 日別・商品別の売上（`sales_daily`）、時間帯別の売上（`hourly_sales`）、客数（`store_daily`） | 店舗・商品・カテゴリ・地域 |
| 在庫（`inventory`） | システムが、置き場にファイルを置く | 日別・商品別の在庫（`inventory_daily`） | なし |
| 会員（`members`） | システムが、置き場にファイルを置く | 会員の来店（`member_visits`） | 会員 |

- ファイルは「システム × 表 × 月」で 1 つ。一覧の表は、表で 1 つ。
- どのファイルにも、送り状（件数と、金額・数量の合計を書いたファイル）が付く。レジの送り状は、API が返した件数と合計から、バッチが作る。

### レジの API の流れ

| 順 | すること |
|---|---|
| 1 | バッチが、表と期間（31 日以内）を指定して、CSV の作成を依頼する |
| 2 | レジは、その場では返さず、裏で CSV を作る |
| 3 | バッチが、出来たかを聞く。出来ていれば、件数・合計と、ダウンロードの URL（1 時間で切れる）が返る。作成に失敗していれば、「失敗」が返る |
| 4 | バッチが、ファイルを受け取り、件数と合計を確かめて、置き場に置く |

### バッチの段

| 段 | すること |
|---|---|
| ⓪ 受け取る | レジの API から、表 × 月のファイルを受け取り、置き場に置く |
| ① 載せる | 置き場のファイルを、load job で BigQuery の明細に載せる。その月の分を置き換える（今と同じ） |
| ② 集計する | BigQuery の中で、3 つのシステムの明細を合わせて集計する（今の 4 本。読む先が 3 つになる） |
| ③ 配る | 集計の表と、チャットが読む日次のデータ・一覧を、アプリの DB に置く。月ごとに置き換える |
| ④ 確かめる | 下の 3 つ。どれか 1 つでも合わなければ、バッチを失敗で終える |

### 確かめ方

| 確認 | 比べるもの |
|---|---|
| 受け取りの確認 | 送り状と、BigQuery の明細を、表 × 月ごとに、件数と合計で比べる。レジは、その前に、API が返した件数・合計と、受け取ったファイルも比べる |
| 集計の確認 | BigQuery の中で、集計の表の合計が、明細の合計と合うか。キーの重なりと欠けがないか |
| 配りの確認 | BigQuery と、アプリの DB に置いた表を、表 × 月ごとに、件数と合計で比べる |

| 表 | 送り状に書く合計 |
|---|---|
| `sales_daily` | 数量（`units`）、売上（`sales_amount`） |
| `hourly_sales` | 売上（`sales_amount`） |
| `store_daily` | 客数（`customers`） |
| `inventory_daily` | 在庫（`stock_end`）、入荷（`received`） |
| `member_visits` | 金額（`amount`） |
| 一覧の表 | 件数だけ |

### データの持ち主と、変えないこと

- 店舗番号・商品番号・会員番号は、3 つのシステムで同じ。
- 今の 4 つの集計と画面は変えない。在庫回転率（レジの売上と、在庫システムの在庫）や、会員の売上の割合（会員システムと、レジの売上）が、2 つのシステムを合わせた数字になる。
- 日付の表（`calendar_days`）と、データの情報（`dataset_info`）は、どのシステムの物でもない。アプリの DB が自分で持つ。データを作った日は、バッチが全期間を配ったときに、その日に書き換える。
- 利用者（`users`）も、アプリの DB が持つ。店長は担当の店舗を指すので、店舗の一覧が配られた後に作る。
- 今の突き合わせ（集計テーブルを、DB で直接集計した値と、行ごとに比べる。`batch verify`）は、毎日の `run` から外す。集計の SQL を変えたときに、アプリの DB の上で手で流す。
- データは、今と同じ乱数の種で作る。切り替えの前と後で、チャットと集計のページの数字は変わらない。
- 会計のシステムは作らない（元になるデータが無い）。ネット注文は、この形ができてから、4 つ目のシステムとして足す（別の ADR）。

## 理由

- 今の向き（アプリの DB → BigQuery → 同じ DB）は、現実と逆。現実は、各システム → 分析用の置き場 → アプリ。分析用の置き場は、複数の出どころのデータを 1 か所で分析する所で、出どころの例に POS の取引が挙がっている（Google Cloud の解説）。小売の製品でも、POS・注文管理・商品管理・店舗在庫・会計・分析は別のアプリケーションで、売上のデータは確かめてから下流に渡す（Oracle Retail Sales Audit の文書。1 社の製品の例）。
- 借りる形のレジは、データを API とファイルで出す。スマレジには、取引明細の CSV を作る API がある。期間（31 日以内）を指定して依頼すると、非同期で作られ、期限つき（1 時間）のダウンロードの URL が知らされる。レジの受け取り方は、この流れに合わせる。Square は、売上の指標を問い合わせる REST API を出している。どちらの公式の文書にも、DB につなぐ方法は載っていない（「つなげない」と明記した文も無い）。
- 受け取り方は、システムごとに違ってよい。置き場に集めれば、そこから後ろは同じ流れになる（ここでの判断）。在庫と会員の製品の出し方は、確かめていない。
- DB の写しをもらう形もある。Oracle の大企業向けの製品は、本番 DB の一部の表を、読み取り専用の写しとして、客の側の DB に複製できる。StoreChat の利用者は、CSV を手作業で取り出して Excel で集計している（[利用者](../users.md)）。その CSV が自動で届く形にするのが、利用者の今の仕事に近い（ここでの判断）。
- Cloud Storage のファイルを load job で載せるのは、BigQuery の公式の形。load job は、全部入るか、1 件も入らないかのどちらかになる。共有スロットなら無料。元のデータがあまり変わらない、または常に最新の結果が要らないなら、load job は安く済みうる（BigQuery 公式）。
- ファイルのままでは、システムをまたぐ集計ができない。載せて合わせる先が要る。
- StoreChat の DB は、業務の DB ではなく、分析アプリの DB。配られる側に置くと、アプリは各システムに触らずに済む。BigQuery のデータを定期的に AlloyDB に置いてアプリに出す形は、Google の公式文書が案内している。
- 出どころに DB が無いので、今の突き合わせ（元の DB で集計を計算し直す）は、相手が無くなる。システムの間の受け渡しは、送り側と受け側で照合し、件数や合計（control totals）を一致させる（米国 GAO の監査マニュアル）。分析用の置き場に取り込んだ後の照合も、元のシステムと件数・金額の合計を合わせる形が書かれている（ISACA Journal の記事）。Google の移行の検証の道具も、元と先を、件数・SUM などの集計で比べる。集計の表は、「条件に反する行を返す SQL が 0 行」で確かめるのが、Dataform・dbt に共通の形。
- 明細は、届いたままの形で置き、集計は別のデータセットに置く（今の `storechat_raw` と `storechat_mart` の分け方）。明細のデータセットは、出どころのシステムごとに分ける（Google Cloud Cortex Framework の導入手順と、dbt Labs のガイド。BigQuery 全般の指針としては、見つかっていない）。
- 本部の分析担当の困りごとに「データが分かれていて、更新が遅れる」がある（[利用者](../users.md)）。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| システムごとに DB を作り、そこから写す | 大企業向けの製品にある形。利用者の今の仕事（CSV を取り出す）と離れる。DB と接続の秘密が 3 つずつ増える |
| レジも、ファイルを置き場に直接置く（API を作らない） | 作る物は少ない。レジの実際の出し方（依頼して受け取る）と、やり直し・期限の扱いが、再現されない |
| レジの API から、明細を 1 件ずつ（ページごとに）読む | まとめて受け取る CSV の作成の API がある（スマレジ）。行が多い明細は、ファイルで受け取る |
| ダウンロードの URL を、Webhook で受け取る（スマレジと同じ） | バッチは、起動して終わるジョブで、Webhook を受けられない。受け口を API に足すと、動く物が増える。出来たかを聞きに行く形で代える |
| 3 つのシステムとも、API で受け取る | 在庫と会員の製品の出し方は、確かめていない。受け取り方が 2 通りある方が、置き場に集める理由が出る（ここでの判断） |
| DB の変更を流し続ける（Datastream） | 出どころが DB のときの方法。ファイルで受け取る形には、つなぐ DB が無い。データは固定で、ほぼリアルタイムの写しが要らない |
| Cloud Storage からの定期の読み込みを、BigQuery Data Transfer Service に任せる | 公式が勧める手段。載せた後の確認・集計・配りを、1 回の流れで続けたい。月ごとの置き換えと並行は、Go のバッチがもう持っている（ADR-0042） |
| 今の DB のまま、ネット注文の DB を 1 つ足す | 売上・在庫・会員が 1 つの DB にある所と、データの向きが、現実と違うまま残る |
| アプリの DB の日次のデータは、今のまま seed が直接入れる | 同じデータを 2 か所に入れることになり、アプリの DB が配られる側にならない |
| チャットが BigQuery を直接読む | 質問のたびに問い合わせの費用がかかる（ADR-0042） |
| 配るのを、BigQuery の `EXPORT DATA`（AlloyDB への書き出し）で行う | Enterprise 以上のエディションだけで使える。オンデマンドの課金では使えない（BigQuery 公式）。今の戻し方と同じく、Go のバッチが運ぶ |
| レジを、レシート 1 枚ずつの明細から作る | 明細が 1,000 万行を超え、今のデータと数字を合わせる作り直しになる |
| 毎日の突き合わせを、今のまま残す | 上の理由のとおり |
| 確認を Dataform・dbt のテストの機能で書く | ADR-0042 と同じ（SQL は Go のコードに置く）。考え方だけ使う |

## 引き換え

- システムの側は、作り物。今のデータの生成器が、3 つのシステムの代わりになる。実在の製品の CSV の列には合わせない。
- レジの API は、スマレジの流れ（依頼 → 非同期で作成 → 期限つきの URL）だけを真似る。Webhook・認証の方式・項目は、真似ない。
- ファイルは、1 回出したら変わらない（データが固定）。毎日新しいファイルが届く所と、遅れて届く日・届かない日の扱いは、再現しない。ファイルの単位は、日ではなく月（今の仕事の単位と同じ）。
- 送り状の形（件数と合計を、別のファイルで付ける）は、ここでの設計。出典にあるのは、「送り側と受け側で、件数や合計を一致させる」まで。
- データは架空で、外の実システムとはつながない。PRD の「やらないこと」の文（POS・在庫システムとの連携）は、「実在のシステムとの連携」に書き直す。
- アプリの DB の日次のデータは、配られた写しになる。最大 1 日遅れる（データは固定なので、結果は変わらない）。
- 現実の売上の突き合わせ（レジで数えた額と、取引から計算した額の差。取引のヘッダーと明細の合計）は、再現しない。レジの現金と、取引 1 件ずつの明細を持たないため。再現するのは、受け取った後の照合（送り状と、載せた先の、件数と合計）。
- 毎日の確認は、件数と合計になる。合計が同じで行の値だけが違う誤りは、SQL の突き合わせを手で流すまで見つからない。
- 手元では、BigQuery も、Cloud Storage も、レジの API も使わない。ファイルは 3 つのシステムともフォルダに出し、`batch local` が、アプリの DB に直接入れて、DB の中で集計する。
- 置き場のバケット、ファイルを出すジョブ、模擬のレジのサービス（使わない間は 0 台）が増える。全期間の `run` に、受け取る時間と、配る時間が足される。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | Cloud Storage のバケット 1 つ。BigQuery のデータセットと同じ場所（東京）。システムごとのフォルダ（`pos/`・`inventory/`・`members/`）。手元は、フォルダ |
| ファイル | CSV（UTF-8、見出しの行つき、圧縮しない）。列の順は、BigQuery の表と同じ。名前は `<システム>/<表>/<YYYY-MM>.csv`。一覧の表は `<システム>/<表>/all.csv` |
| 送り状 | 同じ名前で、末尾が `.manifest.json`。件数と、上の表の合計。データのファイルを置き終えてから置く。送り状が無いファイルは載せずに、バッチを失敗で終える |
| ファイルを出す側 | 新しい入口 `backend/cmd/sources`。今の生成器（[ADR-0006](0006-synthetic-data.md) の種は変えない）のデータを、ファイルと送り状にして出す。出すシステムを選べる。本番は、在庫と会員だけを置き場に出す（レジの分は、模擬のレジが、起動のときに同じ生成器で作ってメモリに持つ）。手元は、3 つとも置き場のフォルダに出し、API を通さない。本番は、Cloud Run のジョブ `storechat-sources`（イメージは API と同じ）。手で流す |
| 模擬のレジ | 新しい入口 `backend/cmd/pos`（HTTP のサーバー）。CSV の作成の依頼・出来たかの確認・ダウンロード・データがある期間を返す。本番は、Cloud Run のサービス `storechat-pos`（イメージは API と同じ。0〜1 台）。公開せず、呼べるのは、バッチのサービスアカウントだけ |
| ⓪ 受け取る | 表 × 月ごとに、依頼 → 出来たかを聞く → 受け取る。失敗は、回数を決めて、間を広げてやり直す。URL の期限が切れたときと、作成が「失敗」で返ったときは、依頼からやり直す。待つ時間に上限を付ける。受け取ったファイルは、gzip を解いて、置き場の同じ名前に上書きする（流し直しても、増えない） |
| seed | アプリの DB に入れるのは、日付・データの情報・利用者だけ。日次のデータと一覧は入れない。利用者は、今もある `seed -users-only` で、配った後に作る |
| BigQuery | 明細のデータセットを、システムごとに分ける（`storechat_raw_pos`・`storechat_raw_inventory`・`storechat_raw_members`）。集計は、今の `storechat_mart`。会員と地域の一覧を、写す表に足す |
| ① 載せる | Cloud Storage の URI を指して load job を流し、その月の分（`表$YYYYMM`）を上書きする。バッチは、ファイルの中身を運ばない。仕事の単位は、今と同じ「表 × 月」 |
| ③ 配る | 月ごとに、1 つのトランザクションで置き換える（今の戻し方と同じ）。一覧の表は、番号で上書きする（ほかの表から指されているので、消して入れ直さない）。一覧は、子の表より先に入れる |
| ④ 確かめる | 件数と合計の問い合わせにも、課金の上限（`MaxBytesBilled`）を付ける。毎日の範囲は、載せた月だけ |
| バッチ | 置き場を読む所と、レジの API を呼ぶ所は、`warehouse` の子フォルダに足す（[ADR-0032](0032-feature-modules.md) の規則は変えない）。アプリの DB から読んで BigQuery に写す道は、無くす。段の名前は「受け取る・載せる・集計する・配る・確かめる」 |
| 手元 | 順は、migrate → seed（日付・データの情報）→ `sources` → `batch local` → `seed -users-only` → 予測。`batch local` も、送り状と、入れた先（アプリの DB）の件数と合計を比べる |
| 権限 | バケットに、ファイルを出すジョブ（書く）と、バッチ（読む・レジのフォルダに書く）の権限を、別々に付ける。接続の秘密は増えない |
| 足す依存 | Cloud Storage の Go クライアント（`cloud.google.com/go/storage`） |
| 作る順 | 置き場から後ろ（載せる・集計する・配る・確かめる）を先に通す。その間、レジのファイルも置き場に直接出す。レジの API と「受け取る」は、最後に、置き場の手前に足す |
| 切り替え | ファイルを全部出し、全期間の `run` を流す。アプリの DB は月ごとに置き換わるので、止めずに切り替えられる。前と後で、E2E と画面の数字が同じことを確かめる |

## 出典

- [What is a Data Warehouse?](https://cloud.google.com/learn/what-is-a-data-warehouse)（Google Cloud。複数の出どころのデータを分析する置き場。BigQuery を提供する側の説明）
- [取引明細一覧CSV作成](https://developers.smaregi.dev/platform-api-reference/apis/pos/operations/posttransactionsdetailsoutfileasync/)（スマレジ・プラットフォーム API の公式。CSV を非同期で作り、ダウンロードの URL を Webhook で知らせる。期間は 31 日以内、URL の期限は 1 時間、CSV は gzip）
- [Reporting API Overview](https://developer.squareup.com/docs/reporting-api)（Square の公式。売上・決済・顧客・商品の指標を問い合わせる REST API）
- [Replicate and integrate Oracle Retail Merchandising Cloud Services data access schema (DAS)](https://docs.oracle.com/en/solutions/retail-das-on-oci/index.html)（Oracle 公式。本番 DB の一部の表を、読み取り専用の写しとして、客の側の DB に一方向で複製する。2023-02。1 社の製品の例）
- [Batch load data](https://docs.cloud.google.com/bigquery/docs/batch-loading-data)（BigQuery 公式。Cloud Storage のファイルを load job で載せる。全部入るか、1 件も入らないか。共有スロットなら無料）
- [Introduction to loading data](https://docs.cloud.google.com/bigquery/docs/loading-data)（BigQuery 公式。バッチ・ストリーミング・CDC・連携の 4 つの方法。元があまり変わらないなら load job。2026-12-10 更新）
- [Loading CSV data from Cloud Storage](https://docs.cloud.google.com/bigquery/docs/loading-data-cloud-storage-csv)（BigQuery 公式。バケットは、データセットと同じ場所に置く。読むのに要る権限）
- [What is BigQuery Data Transfer Service?](https://docs.cloud.google.com/bigquery/docs/dts-introduction)（BigQuery 公式。Cloud Storage や SaaS からの、予定を組んだ読み込み。選ばなかった案）
- [Datastream release notes](https://docs.cloud.google.com/datastream/docs/release-notes)（Datastream 公式。出どころの広がり。Google Cloud の出どころの CDC に、月 100 GiB の無料枠。2026-12-10 更新。選ばなかった案）
- [Choose how to access BigQuery data from AlloyDB](https://docs.cloud.google.com/alloydb/docs/choose-access-bigquery-data-from-alloydb)（AlloyDB 公式。BigQuery のデータを定期的に AlloyDB に置いて、アプリに出す。2026-12 更新）
- [Export data to AlloyDB (reverse ETL)](https://docs.cloud.google.com/bigquery/docs/export-to-alloydb)（BigQuery 公式。AlloyDB への書き出しは、Enterprise・Enterprise Plus のエディションだけ）
- [Federal Information System Controls Audit Manual（2024 Revision）](https://www.gao.gov/assets/gao-24-107026.pdf)（米国 GAO の監査マニュアル。統制 BP.01.01.02・BP.05.04.04。送り側と受け側で照合し、control totals を一致させる。分析の基盤に限った文書ではない）
- [Achieving Data Warehouse Nirvana](https://www.isaca.org/resources/isaca-journal/past-issues/2010/achieving-data-warehouse-nirvana)（ISACA Journal の記事。2010-07。取り込んだ後に、元のシステムと件数・金額の合計・キー単位の金額を合わせる）
- [Validate your data warehouse migration](https://docs.cloud.google.com/bigquery/docs/migration/migration-validation)（BigQuery 公式。移行の検証。元と先を、スキーマ・件数や SUM などの集計・行で比べる。プレビューの機能）
- [Data Validation Tool](https://github.com/GoogleCloudPlatform/professional-services-data-validator)（Google Cloud が出している道具。件数・合計・平均・最小・最大を、元と先で比べる）
- [Test tables with assertions](https://docs.cloud.google.com/dataform/docs/assertions)（Dataform 公式。条件に反する行を探す問い合わせ。1 行でも返れば失敗）
- [Add data tests to your DAG](https://docs.getdbt.com/docs/build/data-tests)（dbt 公式。失敗する行を返す SELECT が 0 行なら合格。2026-12-17 更新）
- [Step 1: Establish workloads](https://docs.cloud.google.com/cortex/docs/v6/deployment-step-one)（Google Cloud Cortex Framework の導入手順。データセットは、データの出どころごとに分けるのを勧める。その製品の中の勧め）
- [Staging: Preparing our atomic building blocks](https://docs.getdbt.com/best-practices/how-we-structure/2-staging)（dbt Labs のガイド。生のデータに近い層は、出どころのシステムごとに分ける。2026-08-25 更新）
- [Sales Audit Overview](https://docs.oracle.com/en/industries/retail/retail-merchandising-foundation-cloud/19.3/rsaat/sales-audit-overview.htm)（Oracle Retail の公式文書。POS と注文管理のデータを受け取り、確かめてから、商品管理・分析・店舗在庫・会計に渡す。版は 19.3。1 社の製品の例）
- [Configuring Totals and Audit Rules](https://docs.oracle.com/en/industries/retail/retail-merchandising-foundation-cloud/latest/rsaim/configuring-totals-and-audit-rules.htm)（Oracle Retail の公式文書。過不足は、数えた額と、取引から見てあるはずの額の差。再現しない所）
- [Validate store transactions for statement calculation](https://learn.microsoft.com/en-us/dynamics365/commerce/valid-checker)（Dynamics 365 Commerce 公式。本部に上げた取引の、ヘッダーと明細の合計を検査する。2026-09 更新。再現しない所）
