# StoreChat 概要

何を作り、どう動き、AI がどこを間違え、どう確かめたかの 1 ページ。細目: [PRD](prd.md)、[Design Doc](design-doc.md)、[ADR](adr/README.md)

| 本物の AI での採点 | 1 問の費用（採点のときの記録。本番は未測定） | テストリスト |
|---|---|---|
| **43 / 43 問**（基準 90%） | **約 0.08 円** | **367 件** |

<img src="images/sales.png" width="640" alt="ホームの右のパネルに答えが出た画面。「直近 4 週の地域別の売上は？」の質問に、返答文、地域ごとの棒グラフ、根拠、次の質問の候補が並び、左にはホームの数字が残っている">

## 何を作ったか

店舗のデータについて文章で質問すると、根拠つきの数字が返るチャット。選択肢を選ぶだけの「ガイド」でも、同じ結果が出る。月ごとの決まった集計は、レポートで見られ、Excel で保存できる。データは、すべて合成した架空のもの。

| 利用者 | 今のやり方 | StoreChat では |
|---|---|---|
| 店長 | POS のレポートとスプレッドシートを開き、集計し直す | 質問の答えが、グラフ・表と根拠つきで出る |
| 本部の分析担当 | CSV を取り出し、Excel で数時間かけて集計する | 結果と集計の条件を、そのまま報告できる。月ごとの集計は、Excel で落とせる |

## 全体の構成

```mermaid
flowchart LR
  U["利用者"] --> W["画面<br/>Next.js"]
  W --> A["API<br/>Go"]
  A -->|"SQL で集計"| D[("DB<br/>PostgreSQL")]
  A -->|"使う集計を選ばせる"| L["AI<br/>Claude API"]
  F["予測<br/>Python"] -->|"予測を入れる"| D
  S[("レジ・在庫・会員の<br/>システムの DB")] -->|"① 変更を写す"| Q[("BigQuery<br/>② SQL で集計")]
  Q -->|"③ 配る"| D
```

AI は、使う集計を選ぶだけ。数字は、API が DB から出す。DB のデータは、レジ・在庫・会員のシステムの DB の変更を BigQuery に写し、日次のバッチ（Go）が中で集計して、DB に配って作る（①〜③。[ADR-0047](adr/0047-source-databases-cdc.md)）。部品と置き場所は [Design Doc](design-doc.md#構成)。

| フォルダ | 中身 |
|---|---|
| `frontend/` | 画面（Next.js） |
| `backend/` | API と日次のバッチ（Go）。機能ごとにフォルダを分ける |
| `forecaster/` | 予測を作る（Python・LightGBM） |
| `evals/` | AI の採点 |
| `ops/` | 公開の手順（Terraform、配備のスクリプト） |
| `scripts/` | 起動、テスト、文書の検査 |
| `docs/`、`openapi.yaml` | 設計書、ADR、API 仕様 |

全体の木は、[設計書](design.md#ディレクトリ構成)。

## 人と AI の分担

| すること | 人 | AI |
|---|---|---|
| 何を作るか（PRD）、設計の判断（ADR） | 決める | 下書きを書く |
| テストリスト | 仕様として正しいかを確かめる | 書く |
| コードとテスト | 動かして確かめる | テストを先に書いてから、実装する |
| レビュー | Issue にして、直すものを選ぶ | 指摘だけを出す |
| ステップの完了（☑） | 判定する | 判定しない |

決まりは、[ADR-0001](adr/0001-development-approach.md) と [CLAUDE.md](../CLAUDE.md)。

## 質問 1 つの流れ

例: 「直近 4 週の地域別の売上は？」

| 順 | すること | コード |
|---|---|---|
| 1 | 画面のサーバーが、Cookie のトークンを付けて API に渡す。ブラウザは、API を直接呼ばない | [`frontend/app/api/chat/route.ts`](../frontend/app/api/chat/route.ts) |
| 2 | API が、トークンを確かめる | [`backend/internal/auth/`](../backend/internal/auth/) |
| 3 | 今日の回数と費用を数える。上限を超えていたら、AI を呼ばずに断る | [`backend/internal/usage/postgres/ledger.go`](../backend/internal/usage/postgres/ledger.go) |
| 4 | AI が、用意した集計の一覧から 1 つを選び、条件（指標・切り口・期間）を返す | [`backend/internal/chat/claude/claude.go`](../backend/internal/chat/claude/claude.go) |
| 5 | API が、一覧にある集計かを確かめ、先に用意した SQL で集計する | [`backend/internal/chat/service.go`](../backend/internal/chat/service.go)、[`backend/internal/analytics/`](../backend/internal/analytics/) |
| 6 | 返答文・数字・根拠を返し、費用を質問ログに残す | 3 と同じ |

画面のボタンと同じ質問は、手順 4 を飛ばし、登録してある集計で答える（[ADR-0084](adr/0084-verified-questions.md)）。費用は 0 円で、文章の質問の回数には数える。

ガイドモードでも、手順 4 を飛ばす（選んだ条件が、そのまま集計の条件になる）。AI を呼ばないので、費用は 0 円で、文章の質問の上限には数えない。ガイドの回数は別に、1 人 1 日 200 回まで（[ADR-0019](adr/0019-guide-mode.md)、[ADR-0028](adr/0028-guide-daily-limit.md)）。

図と、失敗したときの動きは、[Design Doc](design-doc.md#質問-1-つの流れ)。

## 設計の判断

中心は 3 つ。どれも、AI が間違えても、数字と見える範囲が崩れないようにするため。

| 判断 | 理由 |
|---|---|
| AI は、使う集計を選ぶだけ。数字と返答文は、API が作る | AI は計算を間違えることがあり、間違えても見分けられない |
| 店長に見せる店舗の絞り込みは、API がする | AI への指示で隠すと、聞き方しだいで破れる |
| 利用上限は DB で数え、超えたら AI を呼ばずに断る | 費用が読めないと、公開できない |

捨てた案とほかの決定は、[Design Doc](design-doc.md#選んだ案と捨てた案) と [ADR の一覧](adr/README.md)。

## AI が間違えた所

| 起きたこと | 見つけ方 | 直し方 |
|---|---|---|
| 「牛乳の売上は？」に、聞き返さずに断った | 本物の AI での採点（evals） | AI への指示に、商品名が出たら聞き返すことを、理由つきで書いた（[9153d9b](https://github.com/Starlight-Tree/StoreChat/commit/9153d9b)）。今は、聞き返さずに、商品で絞った売上を答える（[ADR-0071](adr/0071-product-sales.md)） |
| 採点の正答率が 85% で、基準の 90% に届かなかった | 同じ | 「先月」を、AI に日付へ直させない。AI に渡す条件を、全部必須にする（[e2ba3bd](https://github.com/Starlight-Tree/StoreChat/commit/e2ba3bd)、[6e3eb13](https://github.com/Starlight-Tree/StoreChat/commit/6e3eb13)） |
| データが 1 か月分しかない年を、1 年分の売上のように見せた | AI に指摘だけを出させたレビュー（[#40](https://github.com/Starlight-Tree/StoreChat/issues/40)） | テストを先に足し、期間を、データがある範囲に切り詰めた（[5263615](https://github.com/Starlight-Tree/StoreChat/commit/5263615)） |
| 質問 1 つの費用を、約 1.3 円と見積もった | 公開した環境の実測（当時の Claude Opus 5.5 で約 2.3 円） | 要件定義の根拠を直し、上限を 1 日 300 円・1 人 100 回へ上げた。請求とも照合した（[実測の記録](nfr-measurement.md)） |
| 公開先の DB で、表を作る処理が権限のエラーで止まった | 配備のときの失敗 | DB の持ち主を直す手順を足した（[3664eb0](https://github.com/Starlight-Tree/StoreChat/commit/3664eb0)） |

レビューの指摘から起票した Issue は、すべて閉じた（[Issues](https://github.com/Starlight-Tree/StoreChat/issues?q=is%3Aissue+is%3Aclosed)）。

## 確かめ方

| 確かめること | 方法 | 結果 |
|---|---|---|
| 判断（集計、上限、見える範囲） | 単体テスト。実装より先に書く | [テストリスト](test-list.md)の 367 件のうち、229 件 |
| つながり（ログインから回答まで） | E2E（API と画面）。プッシュのたびに CI で流す | — |
| AI が質問を読めているか | 本物の AI で採点する（evals） | 43 問中 43 問（基準 90%） |
| 速さ・費用・稼働率 | 公開した環境で測る | [実測の記録](nfr-measurement.md) |
| ステップの完了 | 品質ゲート。判定は人 | [ロードマップ](roadmap.md#品質ゲート) |

## 直すなら、どこを触るか

| 直したいこと | 触る所 | 先にすること |
|---|---|---|
| 集計を足す | [`openapi.yaml`](../openapi.yaml)、[`backend/internal/analytics/`](../backend/internal/analytics/)、AI に渡す一覧（[`tools.go`](../backend/internal/chat/tools.go)）、[`frontend/components/`](../frontend/components/) | テストリストに足し、テストを先に書く |
| 上限を変える | 環境変数。文章の質問は `CHAT_DAILY_QUESTIONS`・`CHAT_DAILY_YEN`、ガイドは `GUIDE_DAILY_ANSWERS`（1 人）・`GUIDE_DAILY_ANSWERS_OVERALL`（全体）、ログインは `LOGIN_OVERALL_PER_MINUTE` | 根拠を直す（[要件定義](requirements.md#非機能要件)の N-04、[ADR-0028](adr/0028-guide-daily-limit.md)、[ADR-0030](adr/0030-open-google-login.md)、[ADR-0025](adr/0025-login-global-limit.md)） |
| モデルを替える | 環境変数 `ANTHROPIC_MODEL`。単価は [`usage.go`](../backend/internal/usage/usage.go) | 新しい ADR を書き、evals で 90% 以上を確かめる |
| 店長が見られる範囲を変える | [`backend/internal/access/`](../backend/internal/access/) | [ADR-0014](adr/0014-roles.md) を置き換える ADR を書く |
| DB の表を変える | [`backend/migrations/`](../backend/migrations/) に、番号順の SQL を足す | [設計書](design.md)の ER 図と DB スキーマを直す |
| レポートの数を足す | 集計テーブル（[`backend/migrations/`](../backend/migrations/)）、バッチの集計の SQL と DB での直接集計（[`backend/internal/warehouse/`](../backend/internal/warehouse/)）、ページと Excel（[`backend/internal/analytics/`](../backend/internal/analytics/)、[`frontend/components/`](../frontend/components/)） | テストリストに足し、テストを先に書く。本番で `batch verify` を流し、直接集計と一致するかを確かめる |
