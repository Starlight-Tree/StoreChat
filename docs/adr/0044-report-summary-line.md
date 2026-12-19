# ADR-0044: レポートの数字の上に、決まった型で作った要点を 1 行出す。AI は呼ばない

ステータス: Accepted ｜ 日付: 2026-12-19 ｜ テーマ: レポートの見せ方 ｜ 要件: C-18、N-01

## 決めたこと

レポートの各ページで、指標の上に、その月の要点を 1 行で出す。文は、API が返した数から、画面が決まった型で組む。AI は呼ばない。

行の右に「くわしく質問する」を置く。押すと質問の画面に移り、その月の質問文が入力欄に入る。送るのは利用者で、AI を呼ぶのは送ったときだけ。

| ページ | 要点に入れるもの | 例（値は見本） |
|---|---|---|
| 売上（全店舗） | 売上の前年比、伸びがいちばん大きい店舗と小さい店舗 | 売上は前年より 3.9% 増。伸びが大きいのは難波店（+7.4%）、小さいのは熊本店（+2.3%）。 |
| 売上（1 店舗） | 売上の前年比、客数と客単価の前年比 | 売上は前年より 4.4% 増。客数は +5.1%、客単価は -0.7%。 |
| 商品 | A ランクの商品の数と売上の割合、欠品がいちばん多い商品 | 売上の 70.0% を、A ランクの 46 商品が占める。欠品が多いのは牛乳 1L（12 日）。 |
| 在庫 | 欠品率、欠品率がいちばん高い店舗 | 欠品率は 2.37%。高いのは新宿店（2.91%）。 |
| 会員の来店 | リピート率、いちばん高い店舗と低い店舗 | リピート率は 62.3%。高いのは新宿店（65.0%）、低いのは豊田店（58.1%）。 |

- 店舗を 1 つ選んだときと、店長には、店舗どうしを比べる句を出さない（店長に、ほかの店舗の名前と数は届いていない。[ADR-0014](0014-roles.md)）。
- 型に要る数がないとき（前の年のデータがない月など）は、その句を省く。句が 1 つも残らなければ、行を出さない。
- 「くわしく質問する」の質問文は、質問カタログにある言い方に、月と店舗を入れたもの。例: 「2026 年 11 月の売上を、店舗別に、前年同月と比べて」。

## 理由

- レポートを開いた人が最初に知りたいのは、「前の年と比べてどうか」と「どこが動いたか」。今は、数字と表から自分で探す。
- このアプリは、数字を AI に作らせない（N-01、[ADR-0008](0008-chat-model.md)）。要点も同じ扱いにすると、誤った文が出ず、開くたびの費用もかからず、テストで確かめられる。
- 決まった型では、「なぜ」には答えられない。「なぜ」を聞く場所はチャット（このアプリのコアジョブ）なので、レポートからつなぐ。
- リンクの名前は、行き先（チャット）でなく、することで書く（「くわしく質問する」）。画面のほかの場所は「質問」「会話」と書いていて、「AI」は入れない。調べた製品も、することの動詞で呼ぶ（Tableau Pulse は「Ask」、Google は「Gemini に相談」）。どの名前がよいかを比べた調査は、見つかっていない。置き場所は、要点のすぐ後（聞く対象のそば）。
- 2025〜2026 年に、数字の上に変化の説明を置く製品が続いた（Shopify・Tableau Pulse・GA4）。Shopify は、要点から AI の助手を開ける。置き場所は製品で分かれていて（Power BI は横の欄）、「これが標準」と述べる中立の資料は見つかっていない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| AI に、開くたびに要点を書かせる | 開くたびに費用がかかる。文が毎回変わり、誤りを evals で見続けることになる。利用上限（[ADR-0009](0009-usage-limits.md)）に数えるかも決める必要がある |
| 日次のバッチで AI に書かせて、DB に置く | 費用は 1 日 1 回で済むが、誤りの問題は同じ。月 × 店舗 × ページの数だけ文が要る |
| API が文を返す | 文は見せ方。見出しや単位と同じく、画面にある方が直しやすい。API は数だけを返す（[ADR-0042](0042-warehouse-batch.md)） |
| 指標の横に、小さな折れ線を付ける | すぐ下のグラフと同じ推移を、2 回描くことになる |
| 異常な月を、色や注釈で示す | 「異常」の基準を決める必要がある。今のデータは、前年比が全店でプラス 2〜7% で、ほぼ何も出ない |

## 引き換え

- 型にない気づき（季節、商品の入れ替わり）は出ない。
- 伸びの大小は、前年比だけで選ぶ。売上の小さい店舗が、先頭に来やすい。
- 「くわしく質問する」のあとの答えは、AI が集計を選ぶ。利用上限に数える。
- Excel には入れない（画面だけ）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | ページの題と月の行の下、指標の上。幅が狭いときは折り返す |
| 文を組む所 | 画面の `frontend/lib/` に置く関数。入力は、`GET /reports/monthly` の返事とページの名前。API と DB は変えない |
| 数の形 | 同じページの指標と同じ丸め。前年比は小数 1 桁で、丸めて 0 なら「前年と同じ（±0.0%）」 |
| 同じ値が並ぶとき | 店舗の番号が小さい方を選ぶ |
| くわしく質問する | 質問の画面を `/?q=質問文` で開く。質問の画面は、文を入力欄に入れるだけで、送らない。入力欄の文字数の上限を超える分は切る |
| テスト | 型ごとの文（全店舗・1 店舗・前の年なし・同じ値）は、関数のテスト。画面に出ること、店長にほかの店舗の名前が出ないこと、「くわしく質問する」で文が入力欄に入り送られないことは、Playwright |

## 出典

- [Shopify Changelog: Data-driven insights now appear on your analytics dashboard](https://changelog.shopify.com/posts/data-driven-insights-now-appear-on-your-analytics-dashboard)（2026-04-28。分析の画面の上に、影響の大きい順に 5 件。「See why」でレポートと AI の助手が開く）
- [Tableau Pulse: Explore metrics](https://docs.salesforce.com/tableau/current/en-us/online/pulse_explore_metrics.md)（指標の変化を文でまとめた要約を、ホームの上に置く）
- [Google Analytics: What's new](https://support.google.com/analytics/answer/13420269)（2025-04-02。数値の変化を説明する文を、詳細レポートの中に出す）
- [Power BI: Copilot でレポートを要約する](https://learn.microsoft.com/en-us/power-bi/create-reports/copilot-pane-summarize-content)（要約は、ページの上でなく、横の欄に出る）
- [Tableau Pulse: Ask Questions and Discover Insights in Tableau Pulse](https://docs.salesforce.com/tableau/current/en-us/online/pulse_ask_discover_qa.md)（質問の入口は「Ask」のボタン。質問の候補は、グラフのすぐ後に並ぶ）
- [Microsoft: Creating a dynamic UX: guidance for generative AI applications](https://learn.microsoft.com/en-us/microsoft-cloud/dev/copilot/isv/ux-guidance)（画面に埋め込んだ入口を、全画面か横の欄の助手と組み合わせる）
- [NN/g: What Is Your Site's AI Chatbot for? Users Can't Tell](https://www.nngroup.com/articles/site-ai-chatbot/)（2026-03-20。入口を、隅の浮いたアイコンだけにしない）
- [GitLab Pajamas: AI-human interaction](https://design.gitlab.com/usability/ai-human-interaction)（2026-12-08 更新。押す所の文に「AI」と製品名を入れない）
- [Google: Google Workspace with Gemini の活用](https://support.google.com/a/users/answer/15146419?hl=ja)（入口の名前が「Gemini に相談」）
