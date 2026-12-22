# ADR-0059: 答えを、報告用の A3 横 1 枚のレポートにまとめる。数字は残った結果と集計から、対策は人が書く

ステータス: Proposed ｜ 日付: 2026-12-23 ｜ テーマ: レポートの見せ方 ｜ 要件: （取り込むときに C の番号を振る）・N-01

## 決めたこと

ガイドの最後と、チャットの答えから、選んだ条件の結果を、A3 横 1 枚のレポートにまとめて出す。紙の組み方は、トヨタ発の A3（背景 → 現状 → 分析 → 対策 → フォロー）に合わせる。数字の欄は API が埋め、対策の欄は人が書く。AI は呼ばない。

| 場所（A3 横・3 列。幅 40:32:28） | 中身 | 出どころ |
|---|---|---|
| 上の帯 | 題（質問の文）、期間・店舗・カテゴリ・データの最終日、作成日（日本時間）、作った人の表示名 | 会話に残った結果と条件 |
| 左: 背景・現状 | 主なグラフ、要点の 1 行、結果の表（上位 10 行まで） | 会話に残った結果。要点は [ADR-0044](0044-report-summary-line.md) の型 |
| 中: 分析 | 前年の同じ期間との差、店舗別・カテゴリ別の内訳（寄与の大きい順に 5 つ）。在庫・予測の結果なら、欠品の見込みと発注点（[ADR-0052](0052-stock-outlook.md)・[ADR-0053](0053-reorder-point.md)） | 同じ条件で、チャットと同じ集計の関数を呼ぶ |
| 右: 対策・フォロー | 「対策」「担当」「期日」「確かめる日」の枠。画面で書けて、空のまま印刷して手で書くこともできる | 人 |
| 下の帯 | 根拠（使った集計と条件。「どう計算した？」と同じ文）、「値はすべて架空です」 | 会話に残った結果 |

- 入口は 2 つ。ガイドは、結果のあとの最後の質問「レポートにまとめますか？」の「A3 レポートにする」。チャットの答え（次の質問の候補から出した答えを含む）は、答えの右下のアイコン。
- 画面は、会話の中に A3 横の紙を出す（ダークでも紙は白）。紙の右上の「↓」で PDF を保存する。
- 結果の種類が 9 つ（`kind`）のうち、計算方法の説明（`calculation`）は対象にしない。

## 理由

- 本部の分析担当のしたいことは「結果と集計の条件を、そのまま報告できる」（[PRD](../prd.md)）。今、報告に使えるのは、画面の写しと CSV だけ。
- A3 は、背景・現状・目標・分析・対策・フォローを 1 枚に収め、左に問題と現状、右に対策を置く（Lean Enterprise Institute）。StoreChat が数字で埋められるのは左と中。対策は、人が考えて書くもの。
- 数字は AI に作らせない（仮説 2・N-01）。BI の道具は、AI が要約の文を書く形が増えている（Power BI の Copilot、Tableau Pulse）。このアプリは、要点を決まった型で作る（ADR-0044）ので、紙でも同じ型を使う。
- 同じ作者の MixSim は、ガイドの最後に A3 横 1 枚のレポートを出し、PDF を API が作る。形をそろえる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| ブラウザの印刷だけにする（A3 横の印刷用の CSS） | いちばん軽いが、紙の崩れ方がブラウザと設定で変わる。MixSim と形が違う |
| 画面が持つ値から PDF を作る | 画面の値を信じることになり、数字が集計と一致する保証（N-01）が API の外に出る |
| 対策の文を AI に書かせる | 数字の読み違いがそのまま紙に残る。ガイドは AI を使わない（[ADR-0019](0019-guide-mode.md)）。費用がかかる |
| 書いた対策を DB に残す | 保存・編集・削除の画面と、ほかの人に見せる決まりが要る。今回は、紙に出すまでにとどめる |
| 今のレポートのページに PDF の保存を足す | 月ごとの決まった数字のページで、選んだ条件に絞った報告にならない |
| A4 縦 | 3 列（現状・分析・対策）が並ばない。MixSim は A4 縦から A3 横に替えた |
| 決まった日に、メールで送る（Tableau・Looker の配信） | 送る仕組みと宛先の管理が要る。コアジョブは、その場で報告すること |

## 引き換え

- 中の欄は、紙を作るたびに集計を走らせる。ガイドの回数の上限（[ADR-0028](0028-guide-daily-limit.md)）に、1 回として数える。
- 表は上位 10 行までしか載らない。全部は、CSV で保存する（C-11）。
- 対策の欄は、保存しない。画面を閉じると消える。
- PDF に日本語のフォントを埋め込むので、API の実行ファイルが大きくなる（MixSim は BIZ UDPGothic の 2 書体）。
- 紙の組み方を、結果の種類ごとに用意する。種類を足したら、紙も足す。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| レポートの API | `POST /reports/a3`（ログイン必須）。本文は会話の番号と、何番目の答えか、対策の欄の文（4 つ。各 200 字まで）。API は、会話に残った結果と条件から作る。本人の会話だけ（ほかの人の会話は 404） |
| 返事 | `Accept: application/json` なら、紙の部品（画面で描く）。`Accept: application/pdf` なら、A3 横 1 枚の PDF（`Content-Disposition: attachment`・`Cache-Control: no-store`） |
| 店長 | 担当の店舗の数字だけ。中の欄の店舗別の内訳は出さない（[ADR-0014](0014-roles.md)） |
| 紙 | 420×297 mm。画面の紙は幅 1280px の決まった大きさで組み、入れ物の幅に合わせて縮める（MixSim と同じ） |
| フォント | BIZ UDPGothic（SIL Open Font License 1.1）を埋め込む。使った文字だけを入れる |
| 入力の検査 | 対策の欄の長さと、答えの番号の範囲。外れたら 400 |
| 質問ログ | `via` に `report` を足す。費用とトークンは 0 |

## 出典

- [Lean Enterprise Institute: A3 Report](https://www.lean.org/lexicon/a3-report/)（問題・分析・対策・計画を A3 の 1 枚に）
- [Lean Enterprise Institute: Managing to Learn の抜粋](https://www.lean.org/Search/Documents/229.pdf)（背景・現状・目標・分析・フォローの欄）
- [Lean Enterprise Institute: How to use A3](https://email.lean.org/hubfs/ebook%20files/How-to-use-A3-PDF-final.pdf)（左に問題と現状、右に対策）
- [Rollstack: Best automated reporting tools for BI teams (2026)](https://www.rollstack.com/blog/best-automated-reporting-tools-for-bi-teams-2026-8-options-compared)（BI の道具の PDF の出し方と配信）
- [Thinklytics: Tableau Pulse vs Power BI Copilot 2026](https://thinklytics.com/insights/tableau-pulse-vs-power-bi-copilot-2026)（AI が書く要約）
- [MixSim の API 仕様（レポートの PDF）](https://github.com/Starlight-Tree/MixSim/blob/main/docs/api.md)（同じ作者のアプリ）
