# 設計書

構成と作り方の方針は [Design Doc](design-doc.md)、決定の理由は [ADR](adr/README.md)、API は [`openapi.yaml`](../openapi.yaml)、データの中身は[データ設計](data-design.md)。

## ディレクトリ構成

```text
StoreChat/
├── frontend/             画面（Next.js）
│   ├── app/              ページと、API への中継
│   │   └── (app)/        質問の画面とレポート。同じレイアウトで包む（URL には出ない。ADR-0045）
│   ├── components/       グラフ、表、入力欄
│   │   └── ui/           取り込んだ部品（ボタン、入力欄、表、ポップオーバー、会話、グラフ。ADR-0040・0041）
│   ├── lib/              openapi.yaml から作った型、中継の共通処理
│   └── e2e/              Playwright
├── backend/              API（Go・Gin）。機能ごとのフォルダに分ける（ADR-0032）
│   ├── cmd/              api、migrate、seed、sources（システムの代わりに、元の DB にデータを入れる）、batch（日次の集計）。部品を作って渡すのは、ここだけ
│   ├── internal/
│   │   ├── access/       店長が見られる範囲
│   │   ├── analytics/    集計の問い・結果・期間と比べ方の規則
│   │   │   ├── http/       集計の入口（売上・ランキング・在庫・欠品・客単価・リピート率・レポート・Excel）
│   │   │   └── postgres/   集計の SQL、集計テーブルの読み出し
│   │   ├── forecast/     予測の型・日数の規則
│   │   │   ├── http/       予測の入口
│   │   │   └── postgres/   予測の読み出し
│   │   ├── warehouse/    日次のバッチの型と流れ（写す・集計する・配る・確かめる。ADR-0042・0047）
│   │   │   ├── bigquery/   集計の SQL・明細と結果の読み出し・件数と合計
│   │   │   ├── datastream/ 元の DB の変更を写すストリームの再開・停止
│   │   │   ├── files/      置き場を読む（手元のフォルダ。batch local 用）
│   │   │   └── postgres/   元の DB の読み出し、配られた表の書き込み、件数と合計、集計テーブルの置き換え、突き合わせ用の直接集計
│   │   ├── usage/        利用上限・費用の計算・会話の履歴の型
│   │   │   └── postgres/   質問の記録・上限・履歴
│   │   ├── preference/   覚えている設定の種類・中身・文（ADR-0077）
│   │   │   ├── http/       覚えている設定の入口
│   │   │   └── postgres/   覚えている設定の読み書き
│   │   ├── auth/         ログイン結果の型・エラー・試行の数え方
│   │   │   ├── http/       ログインの入口
│   │   │   ├── identity/   Identity Platform での確認
│   │   │   └── postgres/   ユーザー
│   │   ├── chat/         質問・ガイドに答える流れ、AI への道具の名前
│   │   │   ├── claude/     Claude API の呼び出し
│   │   │   ├── gemini/     Gemini API の呼び出し（手元だけ。ADR-0036）
│   │   │   └── http/       質問・ガイド・選べるもの・会話の履歴の入口
│   │   ├── http/         入口の組み立て（経路の登録、トークンの確認、/health、/docs）
│   │   │   └── api/        openapi.yaml から作った型と経路（契約）
│   │   ├── httpkit/      入口の共通部（エラーの返し方、結果を API の型にする変換）
│   │   ├── logging/      ログを 1 行の JSON にする（ADR-0034）
│   │   ├── architecture/ import の規則のテスト
│   │   ├── db/           DB 接続
│   │   ├── dbtest/       テスト用の DB
│   │   ├── authtest/     テスト用のログイン基盤
│   │   └── seed/         架空のデータを作り、元の DB の表か、手元のフォルダのファイルと送り状に書く
│   ├── migrations/       テーブル、ビュー
│   └── e2e/              Hurl
├── forecaster/           予測を作る（Python・LightGBM）
├── evals/                LLM の評価（conversations/ は会話の探索）
├── ops/                  公開の手順、配備・DB・秘密のスクリプト
│   ├── terraform/        土台（権限、監視、集計の置き場、日次の実行など）
│   └── terraform-app/    Cloud Run のサービスと Job
├── scripts/              起動、テスト、文書の検査
├── docs/                 設計書、ADR
├── openapi.yaml          API 仕様
├── docker-compose.yml    ローカルの起動
├── .devcontainer/        開発コンテナ
├── nix/                  開発ツールの版（Nix。開発コンテナと CI が同じものを入れる）
├── .githooks/            コミット前の検査
└── .github/workflows/    CI（テスト）と配備
```

backend の機能のフォルダは、ルートに型・規則・流れ、子フォルダに実装と API の入口（`http`）を置く。import の規則は [ADR-0032](adr/0032-feature-modules.md)・[ADR-0033](adr/0033-feature-entrances.md) にあり、`internal/architecture` のテストが確かめる。

経路を探すときは、`openapi.yaml` のタグと `operationId` を見る。例えば、タグが `analytics` の `getSales` は、`analytics/http/sales.go` の `GetSales` にある。

## 画面設計

PC のブラウザで使う（スマートフォンは対象外）。画面は 7 つで、[シナリオ](users.md#ユーザーシナリオ) 1〜3 は、すべて S-02 の中で完結する。S-04 は、毎日の集計を見る画面（[ADR-0042](adr/0042-warehouse-batch.md)）。S-05 は、本部だけが見る、利用の合計の画面（[ADR-0051](adr/0051-role-pages.md)）。S-06 は、決めたアカウント（本番では、公開しているテストアカウント）だけが、AI の書いた SQL を確かめる画面（[ADR-0075](adr/0075-adopted-queries.md)）。[モック](mock/README.md)は、設計のときの見本。

### 画面一覧

| No. | 画面 | 役割 | 機能 | MVP |
|---|---|---|---|---|
| S-01 | ログイン | 認証情報を送り、質問画面に入る | A-01, A-02 | ✓ |
| S-02 | 質問 | 文章で質問し、答えを読む。質問を重ねられる。答えを A3 のレポートにまとめる | A-03, A-05, B-01, B-02, C-01〜C-17, C-19, C-20 | ✓ |
| S-03 | プライバシーポリシー | 受け取る情報と、その扱いを読む。ログインなしで開ける | A-04 | |
| S-04 | レポート | 月ごとの集計を、売上・商品・在庫・会員の来店の 4 ページで読み、Excel で保存する。店舗 × 商品の在庫の推移を、大きなグラフで見る | C-18 | |
| S-05 | 利用状況 | 全員の合計の利用（今日の AI の費用と上限、直近 30 日の日ごとの数）を読む。本部だけ | D-18 | |
| S-06 | 調べた質問 | AI が書いた SQL と答えを見て、採用するか、使わないかを選ぶ。決めたアカウントだけ | D-22 | |
| S-07 | 覚えている設定 | 聞き返しへの答えの一覧を見て、消す。比べ方を選ぶ | C-20 | |

### S-02 質問の部品

| 部品 | 内容 | 機能 | MVP |
|---|---|---|---|
| 入力欄 | 文章を入力して送る | C-01 | ✓ |
| 返答文 | 結果の前に、何の結果かを書く | C-02 | ✓ |
| グラフ | 集計の結果を棒グラフで出す（MVP は月×店舗）。月だけで分けた売上は折れ線。比べた売上は、名前の下に前年同月比（前月比）も出す（[ADR-0084](adr/0084-verified-questions.md)） | C-03 | ✓ |
| 結果の表 | 集計の結果を表で出す | B-01 | ✓ |
| グラフと表の切り替え | 既定はグラフ。質問に「表にして」「表で」があれば表。広い画面で、表が 7 行以下のときは、切り替えずに並べる（[ADR-0086](adr/0086-conversation-page.md)） | C-03 | ✓ |
| 根拠 | 期間と集計の条件（指標・切り口）。グラフでも表でも、常に出す | B-02 | ✓ |
| 断り | 理由つきで断る。表もグラフも出さない。見た目は答えの文と同じ | C-07 | ✓ |
| ログアウト | 左下のアカウントのメニュー | A-03 | |
| 表示名 | 左下のアカウントに、メールアドレスでなく表示名を出す。Google で入った人は、メニューの「表示名」から変えられる。決まりは [ADR-0049](adr/0049-display-name.md) | A-05 | |
| 予測のグラフ | 実績と予測を並べる | C-04 | |
| 会話の流れ | 質問と答えを上から重ねる | C-05 | |
| 発言の時刻 | 自分の発言の前の中央に、薄く「今日 9:05」「昨日 9:05」「11月14日 9:05」（日本時間） | C-05 | |
| 会話の目印 | 発言が 3 つ以上になると、左端に発言ごとの短い線。押すとその発言へ移動する | C-05 | |
| 待ち・エラー | 回答待ちは、回る輪と「回答を作っています…」。失敗は、理由と「もう一度送る」 | C-06 | |
| 調べる答え | 用意した集計で答えられない質問は、「用意した集計に無いので、データを調べています（20 秒ほど）」のあとに、「確かめていない答え」の印・表・期間・使った SQL（畳んである）を出す。採用した SQL で答えたときは、印が「確かめ済み」になり、根拠に「確かめた質問」を足す。グラフ・CSV・A3 は出さない。調べられなければ、断りの文。決まりは [ADR-0072](adr/0072-bigquery-fallback.md)・[ADR-0075](adr/0075-adopted-queries.md) | D-22 | |
| かかった時間 | 答えの前に「完了 2s」（1 秒未満は 1s）。API が測り、返した答えと一緒に残すので、過去の会話でも同じ | C-06 | |
| 質問の例 | 空の画面に出す | C-08 | |
| 聞き返し | 曖昧な質問に聞き返す。見た目は答えの文と同じ | C-09 | |
| 商品の候補 | 名指しした言葉に当てはまる商品を、1 枚のカードに、売上の多い順で縦に並べる。聞き返しの文か、答えのグラフのすぐ下。押すと、AI なしで答える。決まりは [ADR-0071](adr/0071-product-sales.md#候補の見せ方) | C-16 | |
| 覚えている設定 | 答えの文の下に 1 行。見出し（「覚えました」か「覚えている設定」）・中身・「消す」。消すと「消しました。次は、また聞き返します。」に替わる。過去の会話では「消す」を出さない（[ADR-0077](adr/0077-remembered-answers.md)） | C-20 | |
| 計算方法の説明 | 「どう計算した？」への答え | C-10 | |
| 表の並べ替え・CSV | 列の見出しを押して並べ替える。その並びのまま CSV で保存する | C-11 | |
| ホーム | 左の欄のいちばん上。どのページからも、最初の画面へ戻る。左上の「StoreChat」も同じ。最初の画面では、選択中の印を付ける（[ADR-0093](adr/0093-home-link.md)） | C-12・C-18 | |
| 会話の履歴 | 左の欄。「セッション」の見出し（押すと畳める。次に開いたときも同じ）、過去の会話の一覧（題は 1 行。当てると全文と日時）と、「新しいセッション」のボタン。一覧の「…」から削除できる（確認の窓を挟む。[ADR-0048](adr/0048-delete-conversation.md)）。一覧を読むのは、開いたときと、答えが返ったとき。レポートと行き来しても、読み直さない（[ADR-0045](adr/0045-app-frame.md)） | C-12 | |
| 予測の精度 | 過去の予測の当たり具合 | C-13 | |
| テーマの切り替え | 左下のアカウントのメニュー（システム・ライト・ダーク） | C-14 | |
| 利用状況へ | 左下のアカウントのメニューの「利用状況」。本部だけに出す（[ADR-0051](adr/0051-role-pages.md)） | D-18 | |
| 調べた質問へ | 左下のアカウントのメニューの「調べた質問」。採用できる人だけに出す（[ADR-0075](adr/0075-adopted-queries.md)） | D-22 | |
| 覚えている設定へ | 左下のアカウントのメニューの「覚えている設定」。だれにでも出す | C-20 | |
| ガイド | 知りたいことと条件を 1 つずつ選ぶと、AI なしで結果が出る。細かい動きは [ADR-0019](adr/0019-guide-mode.md#画面) | C-15 | |
| A3 のレポート | ガイドの最後の「A3 レポートにする」か、答えの右下のアイコンから、会話の中に A3 横の紙を出し、PDF で保存する。対策の欄は画面で書ける（保存しない）。細かい動きは [ADR-0059](adr/0059-a3-report.md) | C-19 | |
| 次の質問の候補 | 答えの下に 3 つまで出す。押すと、AI なしで答える。決まりは [ADR-0020](adr/0020-next-suggestions.md) | C-16 | |

### 画面遷移

```mermaid
flowchart LR
  A(["URL を開く"]) --> B{"トークンは有効か"}
  B -- なし・期限切れ --> L["S-01 ログイン"]
  B -- 有効 --> Q["S-02 質問"]
  L -- 認証成功 --> Q
  L -- 認証失敗 --> L
  Q -- ログアウト・期限切れ --> L
  Q -- 左の欄の「レポート」 --> R["S-04 レポート"]
  Q -- アカウントのメニューの「利用状況」（本部だけ） --> U["S-05 利用状況"]
  Q -- アカウントのメニューの「調べた質問」（採用できる人だけ） --> V["S-06 調べた質問"]
  Q -- アカウントのメニューの「覚えている設定」 --> M["S-07 覚えている設定"]
  M -- 左の欄の「ホーム」・「新しいセッション」・過去の会話・「最初の画面で変える」 --> Q
  M -- ログアウト・期限切れ --> L
  V -- 左の欄の「ホーム」・「新しいセッション」・過去の会話 --> Q
  V -- ログアウト・期限切れ --> L
  U -- 左の欄の「ホーム」・「新しいセッション」・過去の会話 --> Q
  U -- ログアウト・期限切れ --> L
  R -- 左の欄の「ホーム」・「新しいセッション」・過去の会話 --> Q
  R -- ログアウト・期限切れ --> L
  Q -- 在庫の 3 行・要対応の行 --> T["S-04 在庫の推移"]
  Q -- 要対応の件数・行事の行 --> R
  R -- 発注点・欠品の見込みの商品の名前 --> T
  T -- 「在庫 › 発注点」・左の欄のレポート --> R
  T -- 左の欄の「ホーム」・「新しいセッション」・過去の会話 --> Q
  L -- リンク --> P["S-03 プライバシーポリシー"]
  P -- 戻る --> L
```

### S-04 レポート

左の欄の下の「レポート」の区画（畳める）で、売上・商品・在庫・会員の来店の 4 ページを切り替える。見出しには、「月次レポート › 売上」の形で今のページを出す。URL は `/reports#sales` の形で、月と店舗は `?month=2026-11&store_id=1` で選ぶ（ページを替えても残る）。数は、DB の集計テーブル（`agg_*`。[集計のデータ](#集計のデータ)）を API が読んで返す。

| 部分 | 内容 |
|---|---|
| 上の帯 | 「← ホーム」（[ADR-0093](adr/0093-home-link.md)）、月（集計テーブルにある月）、店舗（本部だけ。店長は担当の店舗に固定で、選ぶ欄は出ない）、「Excel で保存」 |
| 要点 | 指標の上に、その月の要点を 1 行と、「くわしく質問する」。文は決まった型で組み、AI は呼ばない（`frontend/lib/report-summary.ts`。[ADR-0044](adr/0044-report-summary-line.md)） |
| 売上 | 指標は、売上・客数・客単価（前年比つき）の 3 つ。押すと、すぐ下の折れ線グラフ（直近 12 か月は実線、前年の同じ月は灰色の点線）が、その指標に替わる。データが月の途中までの月は、前年の同じ日までと比べ、その月までの線を点線にする（[ADR-0088](adr/0088-month-to-date.md)）。グラフの下のタブは「地域別」（表。本部が全店舗を見るときだけ）・「店舗別」（表）・「時間帯別」（売上の棒グラフ） |
| 商品 | 指標は、A・B・C のランクごとの商品の数と売上の割合。タブは「カテゴリ別」（売上）・「欠品」（欠品が多い商品 5 件）・「ABC 分析」（売上上位 10 件） |
| 在庫 | 指標は、月末の在庫・入荷・欠品率・在庫回転率。タブは「地域別」（本部が全店舗を見るときだけ）・「店舗別」（どちらも表）・「欠品の見込み」（[ADR-0052](adr/0052-stock-outlook.md)）・「発注点」（[ADR-0053](adr/0053-reorder-point.md)）・「行事」（[ADR-0079](adr/0079-event-order-deadline.md)）。後ろの 3 つは、月とは関係なく、データの最後の日の時点 |
| 会員の来店 | 指標は、来店・来店した会員・リピート率・1 回あたりの購入額。タブは「地域別」（本部が全店舗を見るときだけ）・「店舗別」（どちらも表） |

**見た目**

- 注記「データはすべて架空のサンプルです。」は、質問の画面と同じく、画面のいちばん下にいつも出す（表が長いときは、表がその下を流れる）。
- 指標は、枠で囲まず、左から並べる（欄が狭いときは 2 列）。売上の指標だけが、押せる（グラフの切り替え）。どのページも、指標の下に線を引き、その下のタブで中身を分ける。前年比は、丸めて 0 なら色を付けずに「±0.0%」。
- 月別のグラフの縦軸は、0 から始めず、値の幅に合わせる（動きを読む図のため）。幅が小さいときは、いちばん大きい値の 1 割を幅の下限にする（客単価のように、ほとんど動かない数を、大きな上下に見せない）。値のない月には、点を置かない。時間帯別の棒は、0 から。
- 左の欄を畳んだ帯では、「レポート」はアイコンだけで、押すと 4 ページから選べる。
- [モック](mock/README.md#s-04-レポート)は、作り直す前の形。いまの形は、[README](../README.ja.md) の画像。

**店舗を選んだとき**

- 全部の表とグラフが、その店舗だけの数になる。
- 売上の地域別・店舗別の表は、行が 2 つ以上のときだけ、最後に「合計」の行が出る（ほかの表には出ない）。
- 地域別の数は、その地域の店舗の数を足してから割った小計。店舗を選んだときと、店長には、出さない（ほかの店舗の数を含むため。[ADR-0014](adr/0014-roles.md)）。

**API と Excel**

- API は、`GET /reports/monthly`（JSON）と `GET /reports/monthly/excel`（xlsx。`analytics/http/monthly.go`・`excel.go`）。割り算の値は、足し算できる数から API が出す。返事の `period` と `compare_period` は、集計した期間と、比べた前年の期間。集計テーブルが空なら 404（「集計がまだありません」）。
- Excel のシートは、売上・月別・時間帯別・商品・カテゴリ別・在庫・会員の来店。商品のシートは、上位 10 件でなく全部の商品。データが月の途中までの月は、売上と月別のシートの 1 行目に、比べた期間を書く。月別の客数・客単価と、地域の小計は、Excel には入れていない（画面だけ）。
- 「欠品の見込み」のタブだけは、開いたときに `GET /inventory/outlook` を読む（画面の `/api/inventory/outlook` が中継。店舗を選んでいれば、その店舗だけ）。月を替えても、中身は同じ。Excel には入れない。
- 「発注点」のタブも、開いたときに `GET /inventory/reorder-points` を読む（画面の `/api/inventory/reorder-points` が中継。店舗の絞り込みと、月に関係しない点は同じ）。Excel には入れない。発注点は、読むたびにアプリの DB で計算する（表は足さない）。
- 「発注点」の表は、API の順（機会ロスの大きい順）のまま出し、画面では並べ替えない。列・状態・グラフの決まりは [ADR-0053](adr/0053-reorder-point.md#表の列とグラフ)。状態は 1 列で、欠品中か、欠品リスクの段階と確率（[ADR-0069](adr/0069-stockout-terms.md)）。状態ごとの全体の件数は、API の `out_of_stock`・`high_risk`・`medium_risk`・`low_risk`（それ以外は残り）。グラフの部品は `components/stock-trend.tsx`（Recharts）で、API の `stock_history`・`forecast_daily`・`reorder_point_daily`（日ごとの発注点。[ADR-0065](adr/0065-stock-trend.md)）から描く。
- 「行事」のタブは、開いたときに `GET /inventory/event-deadlines` を読む（画面の `/api/inventory/event-deadlines` が中継。店舗の絞り込みと、月に関係しない点は同じ）。行事 × 商品ごとに見出しの行を置き、その下に、足りない見込みの店舗を API の順（期限の早い順）で出す。Excel には入れない。部品は `components/event-deadlines.tsx`。

**在庫の推移のページ**（[ADR-0065](adr/0065-stock-trend.md)）

- URL は `/reports/stock/<店舗の番号>/<商品の番号>`。最初の画面の在庫の 3 行・要対応の各行と、「発注点」「欠品の見込み」の表の商品の名前から開く。左の欄は「在庫」を選んだ形で、上の帯に「← ホーム」と「在庫 › 発注点」へ戻るリンク（[ADR-0093](adr/0093-home-link.md)）。
- 題・状態・数・グラフの中身は、ADR に書いてある。初めの形は [ADR-0065](adr/0065-stock-trend.md)、発注済みの数と「次回発注の入荷」は [ADR-0066](adr/0066-order-lead-time.md)、状態の言葉と、題の横の札は [ADR-0069](adr/0069-stockout-terms.md)、過去の発注の日の発注点と安全在庫、商品の写真は [ADR-0091](adr/0091-past-order-points.md)。グラフの部品は `components/stock-trend-chart.tsx`。
- 題は「<店舗>の<商品>」。店舗は、上の帯の欄か、グラフの下の「店舗別」の表で切り替える（本部だけ。[ADR-0092](adr/0092-stock-trend-stores.md)）。表は、開いたときに `GET /inventory/store-trends` を読む（画面の `/api/inventory/store-trends` が中継）。返事に全店舗の推移が入るので、切り替えるときは読み直さない。部品は `components/stock-stores.tsx`。
- 数は、開いたときに `GET /inventory/stock-trend` を読む（画面の `/api/inventory/stock-trend` が中継）。店長がほかの店舗を開いたとき（403）と、出せないとき（404）は、API の文を出す。Excel には入れない。

### S-05 利用状況

本部だけの画面。アカウントのメニューの「利用状況」から開く（URL は `/usage`）。店長がメニューを持たずに URL を開いたときは、API が 403 を返し、画面は「このページは、本部だけが見られます。」を出す。出すのは全員の合計だけで、人ごとの数・メールアドレス・質問の文は出さない（[ADR-0051](adr/0051-role-pages.md)）。

| 部分 | 内容 |
|---|---|
| 今日 | AI の費用と上限（円）、ガイドの答えの数と上限（回） |
| 直近 30 日 | 日ごとの表（新しい日が上）。日付・使った人・答えた・聞き返し・案内・断った・失敗・ガイドの答え・AI の費用。日は日本時間。記録のない日は 0 |

- API は `GET /usage/daily`（`usage/http`）。使える役割は、API 仕様の操作の `security`（`bearerAuth: [hq]`）に書き、1 か所のミドルウェアが確かめる（`internal/http/roles.go`）。
- 注記「データはすべて架空のサンプルです。」は出さない（実際の利用の数のため）。

### S-06 調べた質問

アカウントのメニューの「調べた質問」から開く（URL は `/explorations`）。調べる AI が書いた SQL と答えを見て、「採用」か「使わない」を選ぶ。見られるのは、決めたアカウントだけで、ほかの人が URL を開いても断る。並びと押せるものは [ADR-0075](adr/0075-adopted-queries.md#採用のページ)。

- API は `GET /explorations`・`PUT /explorations/{answer_id}/review`（`chat/http`）。

### S-07 覚えている設定

アカウントのメニューから開く（URL は `/preferences`）。出すのは、ログインした本人の分だけ（[ADR-0077](adr/0077-remembered-answers.md)）。

| 部分 | 内容 |
|---|---|
| 聞き返しへの答え | 表。聞き返すこと・覚えている答え・覚えた日・「消す」。新しい順。右上に「全部消す」 |
| 比べ方 | 比べない（初め）・前の月・前年の同じ月から 1 つ選ぶ。選ぶとすぐ覚える |
| ホームの指標 | 今の指標の名前と、最初の画面へのリンク（変えるのは最初の画面。[ADR-0068](adr/0068-home-briefing.md)） |

- API は `GET /me/preferences`・`DELETE /me/preferences/{preference_id}`・`DELETE /me/preferences`・`PUT /me/preferences/compare`（`preference/http`）。

### S-02 の状態

```mermaid
stateDiagram-v2
  direction LR
  [*] --> 空
  空 --> 回答待ち: 質問を送る（幅 1280px 未満。URL が /c/会話の番号 に変わる）
  空 --> パネル: 質問を送る・ガイドを開く（幅 1280px 以上。URL は / のまま）
  パネル --> 会話: 広げる・画面を狭くする
  会話 --> パネル: パネルに戻す・広げたあとのブラウザの「戻る」
  パネル --> 空: ×・新しいセッション・ホーム
  空 --> 会話: 過去の会話を開く
  空 --> ガイド: ガイドを開く（幅 1280px より狭いとき）
  ガイド --> 回答待ち: 条件がそろう
  ガイド --> 空: 閉じる
  会話 --> 会話: 過去の会話を開く
  会話 --> 空: 新しいセッション・ホーム・ブラウザの「戻る」
  state 会話 {
    回答待ち --> 結果: 答えた
    回答待ち --> 断り: 答えられない
    回答待ち --> 聞き返し: 曖昧
    回答待ち --> エラー: 失敗
    結果 --> 結果: グラフと表を切り替える
    結果 --> 回答待ち: 次の質問
    断り --> 回答待ち: 次の質問
    聞き返し --> 回答待ち: 答える
    エラー --> 回答待ち: 送り直す
  }
```

ガイドは、会話の途中でも開ける。閉じると、開く前の画面に戻る。パネルの中の移り変わり（ガイド・回答待ち・結果・断りなど）は、会話と同じ（[ADR-0094](adr/0094-conversation-panel.md)）。

### 配置

- S-01: 画面の中央にカード 1 枚。失敗の表示は、カードの中。カードの下に、プライバシーポリシーへのリンク。
- S-02: 下の表。
- S-03: 文章のページ。下に、ログイン画面へ戻るリンク。書く項目は [ADR-0030](adr/0030-open-google-login.md)。

| 場所 | 置くもの |
|---|---|
| 左の欄 | 上にアプリ名、中に「ホーム」・「新しいセッション」と過去の会話、下に「レポート」の区画とアカウントのメニュー。細い帯に畳める（帯の上はロゴだけで、当てると開くアイコンに替わる。帯のどこを押しても開く） |
| 中央 | 会話。ガイドで結果を出したあとは、区切り線「結果が出ました。ガイドを終了します。」。答えの下に、次の質問の候補。答え以外の返事の下には、質問の例と「ガイドモード」（[ADR-0037](adr/0037-guided-replies.md)） |
| 会話の上 | 帯。「← ホーム」、お店の名前と時点、追っている指標の数（[ADR-0086](adr/0086-conversation-page.md)）、「パネルに戻す」（幅 1280px 以上）。空の画面には出さない |
| 右のパネル | 幅 1280px 以上で、最初の画面から聞いたときと、ガイドを開いたとき。幅 440px。上に「会話」・ガイド・「広げる」・×、中に会話、下に入力欄。最初の画面は左に残り、カードの中の入力欄だけが消える（[ADR-0094](adr/0094-conversation-panel.md)） |
| 下 | 入力欄を固定。ガイドは、入力欄の上に開く |
| 右上 | ガイドのアイコン（会話では上の帯、パネルではその上） |
| 空の画面（最初の画面） | 題（お店の名前・業態と店舗の数・時点）の下に、まとめと質問のカード・ホームの指標（4 つ）・推移のグラフ・要対応・店舗別の売上（前年比つき。店長はカテゴリ別）・カテゴリ別の構成（ドーナツ。本部だけ）。出す物と指標の入れ替えは [ADR-0068](adr/0068-home-briefing.md)、並び・まとめの文・質問の列は [ADR-0070](adr/0070-home-grid.md)（質問の列を横 1 行に並べる形は [ADR-0035](adr/0035-example-row.md)）、在庫の 3 件と要対応は [ADR-0082](adr/0082-home-priority-items.md)。ガイドを開くと、見出し「何の数字を見ますか？」 |
| 注記 | 「データはすべて架空のサンプルです。」。最初の画面と会話の画面とも、画面のいちばん下にいつも出す。ページの端まで送っても、画面を弾ませない（Mac で、注記と左の欄がいっしょに揺れるため） |

### 見た目

| 項目 | 決まり |
|---|---|
| そろえる相手 | 同じ作者のアプリ [MixSim](https://github.com/Starlight-Tree/MixSim)。値は `frontend/app/globals.css` の変数。空の画面・チャットの入力欄・左の欄は、Perplexity の画面に寄せる（2026-12-15） |
| 作り方 | 部品ごとの Tailwind CSS のクラスと、shadcn/ui の部品（[ADR-0040](adr/0040-tailwind-shadcn.md)）。会話とグラフも shadcn/ui の部品（[ADR-0041](adr/0041-shadcn-chat-and-chart.md)）。質問の画面とレポートの枠（左の欄と中身）は 1 つの部品 `AppShell`、注記は `SampleNote`（[ADR-0045](adr/0045-app-frame.md)） |
| 配色 | ライトとダーク。既定は OS の設定で、メニューで切り替えられる（C-14） |
| ブランドの色 | ティール。リンク・選択中の項目・入力のカーソル・グラフの線・主なボタンにだけ使う |
| カテゴリの色 | 6 色（`globals.css` の `--category-1`〜`6`）。最初の画面のカテゴリ別の構成だけに使う。色はカテゴリの番号で決め、名前と数を必ず横に出す（[ADR-0070](adr/0070-home-grid.md)） |
| 字体 | Inter と Noto Sans JP。本文は 14px、行間 1.7。いちばん小さい文字は 12px（グラフの前年比と、表の並べ替えの印だけ 11px）。細く描く指定（antialiased）にする |
| 余白 | rem の基準は 14.4px（ブラウザの初めの値の 90%）。画面の幅で決める値は px で書く（[ADR-0087](adr/0087-smaller-type-scale.md)） |
| 形 | 角の丸みは 12px（小さい部品は 8px）。チャットの入力欄は 20px |
| 幅 | 会話と、続けるときの入力欄は、広い画面で 1280px まで、狭い画面で 736px（[ADR-0086](adr/0086-conversation-page.md)）。最初の画面の入力欄は、まとめと質問のカードの内側の幅（カードは、狭い画面で 640px） |
| フォーカス | 橙の線。ログインの入力欄は、橙にせず、枠の色が濃くなる（MixSim と同じ）。チャットの入力欄は、枠を変えず、入力のカーソルで示す |
| 色の意味 | 失敗は赤。断りと聞き返しは、答えと同じ文で、色を付けない |
| MixSim と変える所 | 文字と余白の大きさ（1 段小さい）、グラフの 2 色（背景と 3:1 以上にする）、ログインの見える項目名、質問の例の並べ方、会話の目印の間隔（24px で押せる）、空の画面、チャットの入力欄の枠、左の欄の色、ダークの薄い文字の明るさ、ガイドの絵 |
| ロゴ | ガジュマルの木。ほかのアプリの木とは、形を変える。ファビコンも同じ絵で、ライトは濃い色、ダークは白 |

## ER 図

[データ設計](data-design.md)の項目を、テーブルにする。列の型と制約は、[DB スキーマ](#db-スキーマ)。

### テーブル一覧

| テーブル | 内容 | 粒度 | MVP |
|---|---|---|---|
| regions | 地域 | 地域 | ✓ |
| categories | 商品のカテゴリ | カテゴリ | ✓ |
| stores | 店舗 | 店舗 | ✓ |
| products | 商品 | 商品 | ✓ |
| calendar_days | 日付 | 日 | ✓ |
| sales_daily | 売上 | 商品×店舗×日 | ✓ |
| users | ログインするユーザー | ユーザー | ✓ |
| question_logs | 質問ログ（利用上限の集計にも使う） | 質問 | ✓ |
| adopted_queries | 採用した SQL（調べる AI に渡す見本。[ADR-0075](adr/0075-adopted-queries.md)） | 採用した質問 | |
| home_metrics | 最初の画面の追っている指標（[ADR-0068](adr/0068-home-briefing.md)） | ユーザー | |
| user_preferences | 覚えている設定（[ADR-0077](adr/0077-remembered-answers.md)） | ユーザー×種類×言葉 | |
| dataset_info | 固定のデータの最終日・生成日・乱数の種 | 項目 | ✓ |
| inventory_daily | 在庫 | 商品×店舗×日 | |
| delivery_schedules | 入庫の予定（店舗ごと・カテゴリごとの入庫の曜日。[ADR-0052](adr/0052-stock-outlook.md)） | 店舗×カテゴリ×曜日 | |
| purchase_orders | 発注（発注日・入荷の日・数。まだ届いていない発注も入る。[ADR-0066](adr/0066-order-lead-time.md)） | 店舗×商品×入荷の日 | |
| lead_times | 入荷までの日数（発注した日から入荷の日まで。[ADR-0066](adr/0066-order-lead-time.md)） | 商品 | |
| event_dates | 行事の日（[ADR-0079](adr/0079-event-order-deadline.md)） | 行事×日 | |
| event_products | 行事の時期だけ扱う商品（[ADR-0079](adr/0079-event-order-deadline.md)） | 商品 | |
| hourly_sales | 時間帯別の売上 | 店舗×時間×日 | |
| store_daily | 客数 | 店舗×日 | |
| members | 会員 | 会員 | |
| member_visits | 会員の来店 | 来店 | |
| weather_daily | 気温（日平均気温の実績と平年値。気象庁の観測値を加工。[ADR-0062](adr/0062-weather.md)） | 地域×日 | |
| forecast_runs・forecasts・forecast_scores | 予測と、その当たり具合（[ADR-0012](adr/0012-forecasting.md)） | 予測の実行 | |
| agg_store_month | 月ごとの集計: 売上・客数・在庫・会員の来店（[ADR-0042](adr/0042-warehouse-batch.md)） | 店舗×月 | |
| agg_product_month | 月ごとの集計: 商品の売上・欠品・ABC | 商品×月 | |
| agg_store_product_month | 同じ集計を、店舗の中で | 店舗×商品×月 | |
| agg_store_hour_month | 月ごとの集計: 時間帯別の売上 | 店舗×時間×月 | |

| 出どころ | テーブル |
|---|---|
| レジのシステム（元の DB の `pos`） | regions、categories、stores、products、sales_daily、hourly_sales、store_daily |
| 在庫のシステム（元の DB の `inventory`） | inventory_daily、delivery_schedules、purchase_orders、lead_times、event_dates、event_products |
| 会員のシステム（元の DB の `members`） | members、member_visits |
| 気象のシステム（元の DB の `weather`。気象データの配信元の代わり） | weather_daily |
| アプリが自分で持つ | calendar_days、dataset_info、users、question_logs、adopted_queries、home_metrics、user_preferences、forecast_runs・forecasts・forecast_scores |
| 日次のバッチが作る | agg_store_month、agg_product_month、agg_store_product_month、agg_store_hour_month |

システムから来るテーブルは、日次のバッチが、BigQuery を通して置き換える（[ADR-0047](adr/0047-source-databases-cdc.md)）。元の DB は、同じ列の表を、システムの名前のスキーマに持つ（主キーあり・外部キーなし）。

### 業務データ

```mermaid
erDiagram
  regions ||--o{ stores : "所属"
  categories ||--o{ products : "所属"
  calendar_days ||--o{ sales_daily : "日付"
  stores ||--o{ sales_daily : "店舗"
  products ||--o{ sales_daily : "商品"
  calendar_days ||--o{ inventory_daily : "日付"
  stores ||--o{ inventory_daily : "店舗"
  products ||--o{ inventory_daily : "商品"
  stores ||--o{ delivery_schedules : "店舗"
  categories ||--o{ delivery_schedules : "カテゴリ"
  calendar_days ||--o{ purchase_orders : "発注日"
  stores ||--o{ purchase_orders : "店舗"
  products ||--o{ purchase_orders : "商品"
  products ||--o| lead_times : "入荷までの日数"
  products ||--o| event_products : "行事の商品"
  event_dates }o--o{ event_products : "行事の番号"
  calendar_days ||--o{ hourly_sales : "日付"
  stores ||--o{ hourly_sales : "店舗"
  calendar_days ||--o{ store_daily : "日付"
  stores ||--o{ store_daily : "店舗"
  members ||--o{ member_visits : "来店"
  regions ||--o{ weather_daily : "地域"
  stores ||--o{ member_visits : "店舗"
  calendar_days ||--o{ member_visits : "日付"

  regions["regions（地域）"] {
    smallint region_id PK "地域 ID"
    text region_name UK "地域名"
  }
  categories["categories（カテゴリ）"] {
    smallint category_id PK "カテゴリ ID"
    text category_name UK "カテゴリ名"
  }
  stores["stores（店舗）"] {
    smallint store_id PK "店舗 ID"
    text store_name UK "店舗名"
    smallint region_id FK "地域"
    text location_type "駅前・郊外"
  }
  products["products（商品）"] {
    integer product_id PK "商品 ID"
    text product_name UK "商品名"
    smallint category_id FK "カテゴリ"
    integer base_price "基準価格"
  }
  calendar_days["calendar_days（日付）"] {
    date day_date PK "日付"
    smallint day_of_week "曜日"
    boolean is_holiday "祝日"
    boolean is_long_holiday "連休"
  }
  sales_daily["sales_daily（売上）"] {
    date day_date PK, FK "日付"
    smallint store_id PK, FK "店舗"
    integer product_id PK, FK "商品"
    integer units "販売数"
    integer price "価格"
    integer sales_amount "売上額"
    boolean on_promotion "販促"
  }
  inventory_daily["inventory_daily（在庫）"] {
    date day_date PK, FK "日付"
    smallint store_id PK, FK "店舗"
    integer product_id PK, FK "商品"
    integer stock_end "期末在庫"
    integer received "入庫数"
    boolean stocked_out "欠品"
  }
  delivery_schedules["delivery_schedules（入庫の予定）"] {
    smallint store_id PK, FK "店舗"
    smallint category_id PK, FK "カテゴリ"
    smallint day_of_week PK "入庫の曜日（1〜7。1 が月曜）"
  }
  purchase_orders["purchase_orders（発注）"] {
    date day_date FK "発注日"
    smallint store_id PK, FK "店舗"
    integer product_id PK, FK "商品"
    date arrives_on PK "入荷の日"
    integer units "発注の数"
  }
  lead_times["lead_times（入荷までの日数）"] {
    integer product_id PK, FK "商品"
    smallint lead_days "入荷までの日数"
  }
  event_dates["event_dates（行事の日）"] {
    smallint event_id PK "行事の番号"
    date event_date PK "行事の日"
    text event_name "行事の名前"
  }
  event_products["event_products（行事の商品）"] {
    integer product_id PK, FK "商品"
    smallint event_id "行事の番号"
    smallint sells_before "何日前から扱うか"
    smallint sells_after "何日後まで扱うか"
  }
  weather_daily["weather_daily（気温）"] {
    date day_date PK "日付"
    smallint region_id PK, FK "地域"
    smallint mean_temp_tenths "日平均気温（0.1℃ 単位）"
    smallint normal_temp_tenths "平年値（0.1℃ 単位）"
  }
  hourly_sales["hourly_sales（時間帯別の売上）"] {
    date day_date PK, FK "日付"
    smallint store_id PK, FK "店舗"
    smallint hour PK "時間（8〜21）"
    integer sales_amount "売上額"
  }
  store_daily["store_daily（店舗日次）"] {
    date day_date PK, FK "日付"
    smallint store_id PK, FK "店舗"
    integer customers "客数"
  }
  members["members（会員）"] {
    integer member_id PK "会員番号"
    date registered_on "登録日"
  }
  member_visits["member_visits（会員来店）"] {
    integer visit_id PK "来店 ID"
    integer member_id FK "会員"
    date day_date FK "日付"
    smallint store_id FK "店舗"
    integer amount "金額"
  }
```

### アプリのデータ

```mermaid
erDiagram
  stores |o--o{ users : "担当"
  users ||--o{ question_logs : "質問する"
  users |o--o{ adopted_queries : "採用する"
  users ||--o| home_metrics : "追う"
  users ||--o{ user_preferences : "覚えさせる"
  forecast_runs ||--o{ forecasts : "出す"
  forecast_runs ||--o{ forecast_scores : "評価する"
  stores ||--o{ forecasts : "店舗"
  products ||--o{ forecasts : "商品"
  products ||--o{ forecast_scores : "商品"

  users["users（ユーザー）"] {
    integer user_id PK "ユーザー ID"
    text email UK "メールアドレス"
    text sign_in "入り方（google・password）"
    timestamptz created_at "作成日時"
    timestamptz last_login_at "最後のログイン"
    text role "役割（本部・店長）"
    smallint store_id FK "担当の店舗"
    text display_name "表示名"
  }
  home_metrics["home_metrics（追っている指標）"] {
    integer user_id PK, FK "ユーザー"
    text_array metrics "追っている指標の名前"
    timestamptz updated_at "更新日時"
  }
  user_preferences["user_preferences（覚えている設定）"] {
    bigint preference_id PK "設定 ID"
    integer user_id FK "ユーザー"
    text kind "種類"
    text word "商品の言葉"
    jsonb value "中身"
    timestamptz remembered_at "覚えた日時"
  }
  question_logs["question_logs（質問ログ）"] {
    bigint log_id PK "ログ ID"
    integer user_id FK "ユーザー"
    timestamptz asked_at "質問の日時"
    text question "質問"
    text outcome "答えた・断った（区分）"
    integer tokens "LLM のトークン数"
    numeric cost_yen "LLM の費用"
    uuid conversation_id "会話の番号"
    jsonb basis "結果の計算の条件"
    jsonb reply "返した答え"
    text via "質問の入口（chat・guide・report）"
    jsonb steps "ガイドで会話に出した質問と答え"
    jsonb decision "AI が選んだ集計（道具と引数）"
    boolean explorable "調べられる質問か"
    timestamptz explored_at "調べ始めた日時"
    timestamptz rejected_at "使わないにした日時"
  }
  adopted_queries["adopted_queries（採用した SQL）"] {
    bigint answer_id PK "採用した質問の番号"
    text question "質問"
    text sql "期間を入れ替えられる SQL"
    jsonb result "採用したときの答え"
    timestamptz explored_at "調べた日時"
    integer adopted_by FK "採用した人"
    timestamptz adopted_at "採用した日時"
  }
  forecast_runs["forecast_runs（予測の実行）"] {
    integer run_id PK "実行 ID"
    text method "手法"
    date trained_until "学習の最終日"
    timestamptz created_at "作成日時"
  }
  forecasts["forecasts（予測）"] {
    integer run_id PK, FK "実行"
    smallint store_id PK, FK "店舗"
    integer product_id PK, FK "商品"
    date target_date PK "予測の日"
    numeric predicted_units "予測した販売数"
    numeric upper_units "日ごとの 95% 点"
  }
  forecast_scores["forecast_scores（予測の当たり具合）"] {
    integer run_id PK, FK "実行"
    integer product_id PK, FK "商品"
    text metric PK "指標（RMSSE など）"
    numeric score "スコア"
    numeric baseline_score "ベースラインのスコア"
  }
  dataset_info["dataset_info（データ情報）"] {
    text info_key PK "項目名"
    text info_value "値"
  }
```

### 集計のデータ

日次のバッチが、BigQuery で集計した結果を、月ごとに置き換える（[ADR-0042](adr/0042-warehouse-batch.md)・[ADR-0047](adr/0047-source-databases-cdc.md)）。レポートと Excel は、このテーブルを読む。

列の「商品×日」は、商品と日の組の数（1 店舗の 1 か月なら、200 商品 × 30 日で 6,000）。「店舗×日」も同じ数え方。欠品率は、欠品した組 ÷ 全部の組。

```mermaid
erDiagram
  stores ||--o{ agg_store_month : "店舗"
  products ||--o{ agg_product_month : "商品"
  stores ||--o{ agg_store_product_month : "店舗"
  products ||--o{ agg_store_product_month : "商品"
  stores ||--o{ agg_store_hour_month : "店舗"

  agg_store_month["agg_store_month（店舗×月の集計）"] {
    date year_month PK "年月"
    smallint store_id PK, FK "店舗"
    bigint sales_amount "売上額"
    bigint units "販売数"
    bigint customers "客数"
    bigint month_end_stock "月末在庫"
    bigint received "入庫数"
    integer stockout_item_days "欠品した商品×日"
    integer item_days "全部の商品×日"
    bigint stock_day_sum "日ごとの在庫の合計"
    smallint stock_days "在庫の記録がある日数"
    integer visits "会員の来店の回数"
    integer visiting_members "来店した会員"
    integer repeat_members "2 回以上来た会員"
    bigint member_amount "会員の購入額"
  }
  agg_product_month["agg_product_month（商品×月の集計）"] {
    date year_month PK "年月"
    integer product_id PK, FK "商品"
    bigint sales_amount "売上額"
    bigint units "販売数"
    integer stockout_days "欠品の日数"
    integer item_days "全部の店舗×日"
    integer sales_rank "売上の順位"
    bigint cumulative_sales "売上の累計"
    text abc_class "ABC のランク"
  }
  agg_store_product_month["agg_store_product_month（店舗×商品×月の集計）"] {
    date year_month PK "年月"
    smallint store_id PK, FK "店舗"
    integer product_id PK, FK "商品"
    bigint sales_amount "売上額"
    bigint units "販売数"
    integer stockout_days "欠品の日数"
    integer item_days "全部の日"
    integer sales_rank "店舗の中の売上の順位"
    bigint cumulative_sales "店舗の中の売上の累計"
    text abc_class "店舗の中の ABC のランク"
  }
  agg_store_hour_month["agg_store_hour_month（店舗×時間帯×月の集計）"] {
    date year_month PK "年月"
    smallint store_id PK, FK "店舗"
    smallint hour PK "時間（8〜21）"
    bigint sales_amount "売上額"
  }
```

### 分析用のビュー

アプリは、業務データのテーブルではなく、ビューを読んで集計する。列は、DB スキーマの[ビュー](#ビュー)。

| ビュー | 内容 | 元のテーブル | 質問 | MVP |
|---|---|---|---|---|
| v_sales | 売上 | sales_daily、calendar_days、stores、regions、products、categories | Q-01〜07、22〜25 | ✓ |
| v_hourly_sales | 時間帯別の売上 | hourly_sales、calendar_days、stores、regions | Q-21 | |
| v_inventory_store_month | 月×店舗の回転率・販売率 | inventory_daily、sales_daily、stores | Q-26 | |
| v_stockouts_product_month | 月×商品の欠品の日数 | inventory_daily、products | Q-27 | |
| v_stockouts_store_product_month | 月×店舗×商品の欠品の日数（店長向け） | inventory_daily、products | Q-27 | |
| v_customers_store_month | 月×店舗の客数・客単価 | store_daily、sales_daily、stores | Q-28 | |
| v_repeat_region_month | 月×地域のリピート率 | member_visits、stores、regions | Q-29 | |
| v_forecast_accuracy | 予測の当たり具合 | forecast_scores、forecast_runs、products | Q-30・31 | |

### 切り口と指標の対応

| 切り口・指標 | 出どころ |
|---|---|
| 月 | calendar_days の日付から求める |
| 時間帯 | hourly_sales.hour |
| 地域・店舗 | regions、stores |
| 商品・カテゴリ | products、categories |
| 売上 | sales_daily.sales_amount |
| 在庫・欠品 | inventory_daily |
| 客数・客単価・リピート | store_daily、member_visits |
| 予測・当たり具合 | forecasts、forecast_scores |
| データの最終日・生成日 | 最終日は、sales_daily の最大の日付。生成日は、dataset_info |

### レポートの指標

集計テーブルに置くのは、足し算できる整数だけ。割り算は、API が読むときにする。全店の値は、店舗の行を足してから割る。

| 指標 | 計算 |
|---|---|
| 客単価 | sales_amount ÷ customers。月別のグラフの客単価は、月ごとに同じ計算をする（前年の同じ月も） |
| 地域の小計 | その地域の店舗の行を足してから、この表の割り算をする。前の年は、行がある店舗だけを足す（合計と同じ） |
| 前年比 | 12 か月前の同じ行と比べる。データが月の途中までの月は、前年の同じ日までと比べる（[ADR-0088](adr/0088-month-to-date.md)） |
| 欠品率 | stockout_item_days ÷ item_days |
| 在庫回転率 | units ÷（stock_day_sum ÷ stock_days）。チャットの回転率と同じ（月の販売数 ÷ 日ごとの在庫の平均） |
| リピート率 | repeat_members ÷ visiting_members |
| 1 回あたりの購入額 | member_amount ÷ visits |
| 会員の売上の割合 | member_amount ÷ sales_amount |
| ABC のランク | 売上の大きい順に足し、累計が全体の 70% 以下は A、90% 以下は B、残りは C |
| 累計の割合 | cumulative_sales ÷ 全部の商品の売上 |
| カテゴリ別の売上 | 商品の集計を、products のカテゴリでまとめる |

- 補足: ABC のランクは、同じ売上なら、商品 ID の小さい順に足す。売上が 0 の商品は、累計にかかわらず C。70%・90% は置いた値。
- 補足: 全店の「来店した会員」は、店舗ごとの人数の合計。このデータでは、2 つ以上の店舗に来た会員はいないので、店をまたいで 1 人と数えても同じ値になる。

## DB スキーマ

### 共通ルール

| 項目 | 内容 |
|---|---|
| DB | PostgreSQL |
| 名前 | 英語の小文字 snake_case。テーブルは複数形、主キーは「単数形_id」、外部キーの列は参照先の主キーと同じ名前 |
| 自動採番 | 出どころのシステムが ID を決めるテーブル（一覧・会員の来店）は `BY DEFAULT`（配られた ID をそのまま入れるため）、アプリが作るテーブルは `ALWAYS` |
| NULL | すべての列を NOT NULL にする（CHECK は NULL を通すため）。例外は、users の store_id と、question_logs の conversation_id・basis・reply・steps・decision・explored_at・rejected_at、adopted_queries の adopted_by、forecasts の upper_units |
| 外部キー | 参照先を消すとエラー。ただし、予測の実行を消すと、その予測と当たり具合も消える |
| ビュー | すべて通常のビューにする。実体化は、4-4 で測って遅いときだけ |
| 日本語名 | 表の「論理名」を、DB の COMMENT にも入れる（4-3） |
| 集計テーブル | `agg_` で始め、ビューと同じく「粒度_month」の名前にする。日次のバッチが、月ごとに置き換える（[ADR-0042](adr/0042-warehouse-batch.md)） |

### テーブル

#### regions（地域）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| region_id | 地域 ID | smallint | PK（IDENTITY BY DEFAULT） |
| region_name | 地域名 | text | UNIQUE |

#### categories（カテゴリ）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| category_id | カテゴリ ID | smallint | PK（IDENTITY BY DEFAULT） |
| category_name | カテゴリ名 | text | UNIQUE |

#### stores（店舗）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| store_id | 店舗 ID | smallint | PK（IDENTITY BY DEFAULT） |
| store_name | 店舗名 | text | UNIQUE |
| region_id | 地域 | smallint | FK → regions |
| location_type | 駅前・郊外 | text | CHECK（station・suburb のどちらか） |

#### products（商品）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| product_id | 商品 ID | integer | PK（IDENTITY BY DEFAULT） |
| product_name | 商品名 | text | UNIQUE |
| category_id | カテゴリ | smallint | FK → categories |
| base_price | 基準価格（円） | integer | CHECK（0 より大きい） |

#### calendar_days（日付）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK |
| day_of_week | 曜日 | smallint | CHECK（1〜7。1 が月曜） |
| is_holiday | 祝日 | boolean |  |
| is_long_holiday | 連休 | boolean |  |

#### sales_daily（売上）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK、FK → calendar_days |
| store_id | 店舗 | smallint | PK、FK → stores |
| product_id | 商品 | integer | PK、FK → products |
| units | 販売数 | integer | CHECK（0 以上） |
| price | 価格（円） | integer | CHECK（0 より大きい） |
| sales_amount | 売上額（円） | integer | CHECK（販売数 × 価格 と等しい） |
| on_promotion | 販促 | boolean | 既定値 false |

#### inventory_daily（在庫）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK、FK → calendar_days |
| store_id | 店舗 | smallint | PK、FK → stores |
| product_id | 商品 | integer | PK、FK → products |
| stock_end | 期末在庫 | integer | CHECK（0 以上） |
| received | 入庫数 | integer | CHECK（0 以上） |
| stocked_out | 欠品 | boolean |  |

#### delivery_schedules（入庫の予定）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| store_id | 店舗 | smallint | PK、FK → stores |
| category_id | カテゴリ | smallint | PK、FK → categories |
| day_of_week | 入庫の曜日 | smallint | PK、CHECK（1〜7。1 が月曜） |

他の一覧と違い、配られた分で丸ごと入れ替える（ほかの表から指されないため）。欠品の見込み（[ADR-0052](adr/0052-stock-outlook.md)）と発注点（[ADR-0053](adr/0053-reorder-point.md)）が、次の入庫の日を決めるのに読む。

#### purchase_orders（発注）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 発注日（その日の終わりに出す） | date | FK → calendar_days |
| store_id | 店舗 | smallint | PK、FK → stores |
| product_id | 商品 | integer | PK、FK → products |
| arrives_on | 入荷の日（その日の朝に届く） | date | PK、CHECK（発注日より後） |
| units | 発注の数 | integer | CHECK（1 以上） |

在庫のシステムの記録（[ADR-0066](adr/0066-order-lead-time.md)）。発注日の月ごとに配る。データの最後の日までに出して、まだ届いていない発注（入荷の日が最後の日より後）も入る。届かなかった発注（その日の入庫は 0）も残る。

#### lead_times（入荷までの日数）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| product_id | 商品 | integer | PK、FK → products |
| lead_days | 入荷までの日数（発注した日から入荷の日まで） | smallint | CHECK（1〜7） |

在庫のシステムのマスタ（[ADR-0066](adr/0066-order-lead-time.md)）。乳製品は 2 日、行事の商品は 7 日（[ADR-0079](adr/0079-event-order-deadline.md)）、ほかは 1 日。入庫の予定と同じく、配られた分で丸ごと入れ替える。

#### event_dates（行事の日）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| event_id | 行事の番号 | smallint | PK |
| event_date | 行事の日（いちばん売れる日） | date | PK |
| event_name | 行事の名前 | text | |

在庫のシステムのマスタ（[ADR-0079](adr/0079-event-order-deadline.md)）。データの最後の日より先の行事も入るので、calendar_days は指さない。配られた分で丸ごと入れ替える。

#### event_products（行事の商品）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| product_id | 商品 | integer | PK、FK → products |
| event_id | 行事の番号 | smallint | |
| sells_before | 行事の日の何日前から扱うか | smallint | CHECK（0 以上） |
| sells_after | 行事の日の何日後まで扱うか | smallint | CHECK（0 以上） |

在庫のシステムのマスタ（[ADR-0079](adr/0079-event-order-deadline.md)）。扱う期間の外は、sales_daily にも inventory_daily にも行が無い。配られた分で丸ごと入れ替える。

#### weather_daily（気温）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK |
| region_id | 地域 | smallint | PK、FK → regions |
| mean_temp_tenths | 日平均気温（実績） | smallint | 0.1℃ 単位の整数（263 は 26.3℃） |
| normal_temp_tenths | 日平均気温の平年値（1991〜2020 年） | smallint | 0.1℃ 単位の整数 |

地域の代表の地点（関東＝東京・関西＝大阪・中部＝名古屋・九州＝福岡）の、気象庁の観測値を加工して作った（[ADR-0062](adr/0062-weather.md)。出典：気象庁ホームページ）。2026-12-01 からは、平年値に架空のずれを足した値（[ADR-0090](adr/0090-daily-synthetic-data.md)）。値は 0.1℃ 単位の整数にして、日次の集計が件数と合計で確かめられるようにする。日付は、暦（calendar_days）と別の出どころなので、指さない。今は、seed が飲料の売上を動かすのに使うだけで、画面・チャット・予測は読まない。

#### hourly_sales（時間帯別の売上）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK、FK → calendar_days |
| store_id | 店舗 | smallint | PK、FK → stores |
| hour | 時間 | smallint | PK、CHECK（8〜21） |
| sales_amount | 売上額（円） | integer | CHECK（0 以上） |

#### store_daily（店舗日次）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| day_date | 日付 | date | PK、FK → calendar_days |
| store_id | 店舗 | smallint | PK、FK → stores |
| customers | 客数 | integer | CHECK（0 以上） |

#### members（会員）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| member_id | 会員番号 | integer | PK（IDENTITY BY DEFAULT） |
| registered_on | 登録日 | date |  |

#### member_visits（会員来店）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| visit_id | 来店 ID | integer | PK（IDENTITY BY DEFAULT） |
| member_id | 会員 | integer | FK → members |
| day_date | 日付 | date | FK → calendar_days |
| store_id | 店舗 | smallint | FK → stores |
| amount | 金額（円） | integer | CHECK（0 以上） |

#### users（ユーザー）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| user_id | ユーザー ID | integer | PK（IDENTITY ALWAYS） |
| email | メールアドレス | text | UNIQUE、CHECK（小文字にそろえる） |
| sign_in | 入り方 | text | CHECK（google・password のどちらか）。パスワードは、アプリでは保存しない（[ADR-0029](adr/0029-identity-platform-login.md)） |
| created_at | 作成日時 | timestamptz | 既定値 now() |
| last_login_at | 最後のログイン | timestamptz | 既定値 now()。Google で入った本部の行は、ここから 90 日で消す（[ADR-0030](adr/0030-open-google-login.md)） |
| role | 役割（本部・店長） | text | 既定値 hq、CHECK（hq・manager のどちらか） |
| store_id | 担当の店舗 | smallint | FK → stores、NULL 可。CHECK（店長は必須、本部は空） |
| display_name | 表示名 | text | CHECK（1〜50 文字、前後に空白がない）。左下のアカウントに出す。初めの値は、メールの @ より前（行を足すとき、渡さなければ DB の挿入前の処理が入れる。[ADR-0049](adr/0049-display-name.md)） |

#### question_logs（質問ログ）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| log_id | ログ ID | bigint | PK（IDENTITY ALWAYS） |
| user_id | ユーザー | integer | FK → users |
| asked_at | 質問の日時 | timestamptz | 既定値 now() |
| question | 質問 | text |  |
| outcome | 答えた・断った（区分） | text | CHECK（answered・clarify・guided・error・refused_no_data・refused_out_of_scope・refused_invalid・refused_limit のどれか） |
| tokens | LLM のトークン数 | integer | 既定値 0、CHECK（0 以上） |
| cost_yen | LLM の費用（円） | numeric(10,2) | 既定値 0、CHECK（0 以上） |
| conversation_id | 会話の番号 | uuid | NULL 可 |
| basis | 結果の計算の条件 | jsonb | NULL 可 |
| reply | 返した答え | jsonb | NULL 可 |
| via | 質問の入口（文章の質問・ガイド・A3 のレポート） | text | 既定値 'chat'、CHECK（chat・guide・report のどれか）。回数の上限は、入口ごとに数える。report はガイドの回数に数える（[ADR-0019](adr/0019-guide-mode.md)・[ADR-0028](adr/0028-guide-daily-limit.md)・[ADR-0059](adr/0059-a3-report.md)）。report の行には、会話の番号を付けない |
| steps | ガイドで会話に出した、質問の文と選んだものの組 | jsonb | NULL 可。ガイドの答えだけに入る（[ADR-0019](adr/0019-guide-mode.md)） |
| decision | AI が選んだ集計（道具の名前と引数） | jsonb | NULL 可。答えと聞き返しだけに入る（断り・ガイド・「どう計算した？」の行には入らない。[ADR-0027](adr/0027-follow-up-context.md)）。聞き返しには、聞いたことの種類と、聞き返しが続いたときはそれまでの質問の文も入れる（[ADR-0077](adr/0077-remembered-answers.md)） |
| explorable | 断ったが、調べられる質問か | boolean | 既定値 false。用意した集計で答えられない、本部の質問だけに付く（[ADR-0072](adr/0072-bigquery-fallback.md)） |
| explored_at | 調べ始めた日時 | timestamptz | NULL 可。全員の 1 日の回数（30 回）を数える。答えが返ると、outcome は answered に変わる |
| rejected_at | 調べた答えを「使わない」にした日時 | timestamptz | NULL 可（[ADR-0075](adr/0075-adopted-queries.md)） |

- 補足: conversation_id と basis は、「どう計算した？」に答えるための列（[ADR-0013](adr/0013-conversation.md)）。basis は、結果を出した質問にだけ入る。reply は、過去の会話を見返すための列（[ADR-0015](adr/0015-conversation-history.md)）。削除した会話の行は、question を空にし、reply・steps・basis・decision・conversation_id を NULL にする（[ADR-0048](adr/0048-delete-conversation.md)）。

#### adopted_queries（採用した SQL）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| answer_id | 採用した質問の番号 | bigint | PK。question_logs の log_id だった番号。質問の記録が 90 日で消えても残すので、外部キーは付けない |
| question | 質問 | text | CHECK（空でない） |
| sql | 期間を入れ替えられる SQL | text | CHECK（空でない）。期間の日付を、`@period_start`・`@period_end` に替えたもの |
| result | 採用したときの答え | jsonb |  |
| explored_at | 調べた日時 | timestamptz |  |
| adopted_by | 採用した人 | integer | FK → users、NULL 可（その人の行が消えたら NULL） |
| adopted_at | 採用した日時 | timestamptz | 既定値 now() |

- 補足: 調べる AI に渡す見本（[ADR-0075](adr/0075-adopted-queries.md)）。50 件まで。取り消すと、行を消す。

#### home_metrics（追っている指標）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| user_id | ユーザー | integer | PK、FK → users（ユーザーの行を消すと、一緒に消える） |
| metrics | 追っている指標の名前（選んだ順） | text[] | CHECK（1〜4 個）。名前（sales・customers・spend・risk・stockout・repeat）と重複は、API が確かめる |
| updated_at | 更新日時 | timestamptz | 既定値 now() |

- 補足: 行が無い人は、初めの 4 つ（sales・customers・spend・risk）を追う（[ADR-0068](adr/0068-home-briefing.md)）。

#### user_preferences（覚えている設定）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| preference_id | 設定 ID | bigint | PK（IDENTITY ALWAYS） |
| user_id | ユーザー | integer | FK → users（ユーザーの行を消すと、一緒に消える） |
| kind | 種類 | text | CHECK（product・dimension・period_and_dimension・forecast_product・compare のどれか） |
| word | 商品の言葉（「バター」） | text | 既定値は空文字。product だけに入る |
| value | 中身（商品の番号・切り口・期間の呼び方・比べ方） | jsonb |  |
| remembered_at | 覚えた日時 | timestamptz | 既定値 now() |

- 補足: user_id・kind・word で 1 行（UNIQUE）。覚え直すと上書きする。聞き返しへの答えは 1 人 50 件までで、超えたら古いものから消す。公開しているテストアカウントの行は、`seed -users-only` で消す（[ADR-0077](adr/0077-remembered-answers.md)）。

#### forecast_runs（予測の実行）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| run_id | 実行 ID | integer | PK（IDENTITY ALWAYS） |
| method | 手法 | text |  |
| trained_until | 学習の最終日 | date |  |
| created_at | 作成日時 | timestamptz | 既定値 now() |

#### forecasts（予測）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| run_id | 実行 | integer | PK、FK → forecast_runs（削除すると連動して消える） |
| store_id | 店舗 | smallint | PK、FK → stores |
| product_id | 商品 | integer | PK、FK → products |
| target_date | 予測の日 | date | PK |
| predicted_units | 予測した販売数 | numeric(10,3) | CHECK（0 以上） |
| upper_units | 日ごとの 95% 点（[ADR-0064](adr/0064-reorder-quantile.md)） | numeric(10,3) | CHECK（predicted_units 以上）。NULL 可 |

- 補足: 予測の日は、データの最終日より先なので、calendar_days への外部キーは付けない。
- 補足: upper_units は、マイグレーション 018 より前に作った回の行だけ NULL（予測を作り直せば入る）。
- 補足: 残すのは、データの日（trained_until）ごとに新しい 1 回を、35 日分。古い回は、予測を保存するときに消える（[ADR-0091](adr/0091-past-order-points.md)）。

#### forecast_scores（予測の当たり具合）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| run_id | 実行 | integer | PK、FK → forecast_runs（削除すると連動して消える） |
| product_id | 商品 | integer | PK、FK → products |
| metric | 指標（RMSSE など） | text | PK |
| score | スコア | numeric(12,6) |  |
| baseline_score | ベースラインのスコア | numeric(12,6) |  |

- 補足: 指標の種類は 5-2 で決めるので、metric に CHECK は付けない。

#### dataset_info（データ情報）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| info_key | 項目名 | text | PK（last_day・generated_on・seed など） |
| info_value | 値 | text |  |

#### agg_store_month（店舗×月の集計）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| year_month | 年月 | date | PK、CHECK（月の 1 日） |
| store_id | 店舗 | smallint | PK、FK → stores |
| sales_amount | 売上額（円） | bigint | CHECK（0 以上） |
| units | 販売数 | bigint | CHECK（0 以上） |
| customers | 客数 | bigint | CHECK（0 以上） |
| month_end_stock | 月末在庫 | bigint | CHECK（0 以上）。その月のデータがある最後の日の、全商品の期末在庫の合計 |
| received | 入庫数 | bigint | CHECK（0 以上） |
| stockout_item_days | 欠品した「商品×日」 | integer | CHECK（0 以上） |
| item_days | 全部の「商品×日」 | integer | CHECK（0 以上） |
| stock_day_sum | 日ごとの在庫の合計 | bigint | CHECK（0 以上）。全商品の期末在庫を、月の全部の日で足した数 |
| stock_days | 在庫の記録がある日数 | smallint | CHECK（0 以上） |
| visits | 会員の来店の回数 | integer | CHECK（0 以上） |
| visiting_members | 来店した会員 | integer | CHECK（0 以上）。同じ人は 1 人 |
| repeat_members | 2 回以上来た会員 | integer | CHECK（0 以上） |
| member_amount | 会員の購入額（円） | bigint | CHECK（0 以上） |

- 補足: 店舗は、stores の全部の行。売上がない店舗も、0 で 1 行ある。

#### agg_product_month（商品×月の集計）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| year_month | 年月 | date | PK、CHECK（月の 1 日） |
| product_id | 商品 | integer | PK、FK → products |
| sales_amount | 売上額（円） | bigint | CHECK（0 以上） |
| units | 販売数 | bigint | CHECK（0 以上） |
| stockout_days | 欠品の日数 | integer | CHECK（0 以上）。その月に欠品した「店舗×日」の数 |
| item_days | 全部の「店舗×日」 | integer | CHECK（0 以上） |
| sales_rank | 売上の順位 | integer | CHECK（1 以上） |
| cumulative_sales | 売上の累計 | bigint | CHECK（0 以上）。1 位から、この商品までの売上の合計 |
| abc_class | ABC のランク | text | CHECK（A・B・C のどれか） |

#### agg_store_product_month（店舗×商品×月の集計）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| year_month | 年月 | date | PK、CHECK（月の 1 日） |
| store_id | 店舗 | smallint | PK、FK → stores |
| product_id | 商品 | integer | PK、FK → products |
| sales_amount | 売上額（円） | bigint | CHECK（0 以上） |
| units | 販売数 | bigint | CHECK（0 以上） |
| stockout_days | 欠品の日数 | integer | CHECK（0 以上） |
| item_days | 全部の日 | integer | CHECK（0 以上） |
| sales_rank | 売上の順位 | integer | CHECK（1 以上）。店舗の中の順位 |
| cumulative_sales | 売上の累計 | bigint | CHECK（0 以上）。店舗の中の累計 |
| abc_class | ABC のランク | text | CHECK（A・B・C のどれか）。店舗の中のランク |

#### agg_store_hour_month（店舗×時間帯×月の集計）

| 列 | 論理名 | 型 | キー・制約 |
|---|---|---|---|
| year_month | 年月 | date | PK、CHECK（月の 1 日） |
| store_id | 店舗 | smallint | PK、FK → stores |
| hour | 時間 | smallint | PK、CHECK（8〜21） |
| sales_amount | 売上額（円） | bigint | CHECK（0 以上） |

### インデックス

| テーブル | 行数 | インデックス（主キー以外） |
|---|---|---|
| sales_daily | 約 219 万（1,096 日 × 10 店舗 × 200 商品。行事の商品は、扱う期間だけ） | (product_id, day_date)、(store_id, day_date) |
| inventory_daily | 約 219 万 | なし |
| member_visits | 約 115 万 | (day_date, store_id) |
| hourly_sales | 約 15 万（1,096 日 × 10 店舗 × 14 時間） | なし |
| agg_store_product_month | 7.2 万（36 か月 × 10 店舗 × 200 商品） | なし |
| question_logs | 質問 1 件に 1 行 | (user_id, conversation_id, log_id DESC)。basis がある行だけ<br>(user_id, conversation_id, log_id)。reply がある行だけ<br>(asked_at)<br>(explored_at)。explored_at がある行だけ |

### ビュー

#### v_sales

| 列 | 論理名 | 元・計算 |
|---|---|---|
| day_date | 日付 | sales_daily |
| year_month | 年月 | calendar_days。月の 1 日の日付 |
| day_of_week | 曜日 | calendar_days |
| store_id | 店舗 ID | sales_daily |
| store_name | 店舗名 | stores |
| region_id | 地域 ID | stores |
| region_name | 地域名 | regions |
| product_id | 商品 ID | sales_daily |
| product_name | 商品名 | products |
| category_id | カテゴリ ID | products |
| category_name | カテゴリ名 | categories |
| units | 販売数 | sales_daily |
| sales_amount | 売上額（円） | sales_daily |

#### v_hourly_sales

| 列 | 論理名 | 元・計算 |
|---|---|---|
| day_date | 日付 | hourly_sales |
| year_month | 年月 | calendar_days。月の 1 日の日付 |
| hour | 時間 | hourly_sales |
| store_id | 店舗 ID | hourly_sales |
| store_name | 店舗名 | stores |
| region_id | 地域 ID | stores |
| region_name | 地域名 | regions |
| sales_amount | 売上額（円） | hourly_sales |

#### v_inventory_store_month

| 列 | 論理名 | 元・計算 |
|---|---|---|
| year_month | 年月 | 月の 1 日の日付 |
| store_id | 店舗 ID | inventory_daily |
| store_name | 店舗名 | stores |
| units_sold | 販売数 | 月の販売数の合計 |
| avg_stock | 平均在庫 | 日ごとの全商品の期末在庫の合計の、月の平均 |
| month_end_stock | 月末在庫 | 月末日の同じ合計 |
| turnover | 回転率 | units_sold ÷ avg_stock |
| sell_through | 販売率 | units_sold ÷（units_sold ＋ month_end_stock） |

#### v_stockouts_product_month

| 列 | 論理名 | 元・計算 |
|---|---|---|
| year_month | 年月 | 月の 1 日の日付 |
| product_id | 商品 ID | inventory_daily |
| product_name | 商品名 | products |
| stockout_days | 欠品の日数 | その月に欠品した「店舗×日」の数 |

#### v_stockouts_store_product_month

| 列 | 論理名 | 元・計算 |
|---|---|---|
| year_month | 年月 | 月の 1 日の日付 |
| store_id | 店舗 ID | inventory_daily |
| product_id | 商品 ID | inventory_daily |
| product_name | 商品名 | products |
| stockout_days | 欠品の日数 | その月に、その店舗で欠品した日の数 |

#### v_customers_store_month

| 列 | 論理名 | 元・計算 |
|---|---|---|
| year_month | 年月 | 月の 1 日の日付 |
| store_id | 店舗 ID | store_daily |
| store_name | 店舗名 | stores |
| customers | 客数 | store_daily の合計 |
| sales_amount | 売上額（円） | sales_daily の合計 |
| avg_spend | 客単価（円） | sales_amount ÷ customers |

#### v_repeat_region_month

| 列 | 論理名 | 元・計算 |
|---|---|---|
| year_month | 年月 | 月の 1 日の日付 |
| region_id | 地域 ID | stores。来店した店舗の地域で数える |
| region_name | 地域名 | regions |
| visiting_members | 来店会員数 | その月にその地域の店舗に来た会員の数 |
| repeat_members | リピート会員数 | そのうち 2 回以上来た会員の数 |
| repeat_rate | リピート率 | repeat_members ÷ visiting_members |

#### v_forecast_accuracy

| 列 | 論理名 | 元・計算 |
|---|---|---|
| run_id | 実行 ID | forecast_scores |
| method | 手法 | forecast_runs |
| trained_until | 学習の最終日 | forecast_runs |
| product_id | 商品 ID | forecast_scores |
| product_name | 商品名 | products |
| metric | 指標 | forecast_scores |
| score | スコア | forecast_scores |
| baseline_score | ベースラインのスコア | forecast_scores |
