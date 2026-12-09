# ヒアリング記録

## 方法

実際の利用者への聞き取りではなく、公開情報で代える（ロードマップ 1-4 の代替）。調査日は 2026-12-09。参照元の多くは、ツールを売る会社のブログや解説なので、数字や効果は、主張として読む。独立した調査は見つからなかった。聞ける相手が見つかれば、この記録に足す。

## 店長

- **どのデータを見るか:** 売上、客数、客単価（売上÷客数）、時間帯・曜日別の実績、売れ筋・死に筋の商品、在庫と在庫回転率、販売率（期間の販売数を、手元の在庫と比べる）。
- **どの道具で見るか:** POS のレポート（売上合計、割引、返品、スタッフ別の日次売上など）と、スプレッドシート。日次の売上報告やチェックリストを、スプレッドシートで回している例がある。
- **困っていること:**
  - 日々の事務作業が多く、売り場の仕事に手が回らない。
  - データが、個人のパソコン・共有フォルダ・メールの添付に散らばる。
  - 店舗ごとにレポートの形式がそろわず、本部が提出状況を手で追う。

## 本部の分析担当

- **仕事の内容:** 店舗別・商品別の集計と分析。在庫水準・入荷・必要量の臨時の報告。需要の傾向と、予測の精度の確認。
- **どの道具で見るか:** Excel、SQL、BI ツール。求人票では、SQL と BI でのデータ抽出が求められている。
- **困っていること:**
  - CSV を手作業で取り出し、Excel で数時間かけて集計する。店舗や商品が増えると限界になる。
  - データの分断、更新の遅れ、VBA や Power Query による集計の属人化。
  - 臨時の集計依頼が、定例の予測作業に上乗せされる。

## 需要予測と発注（店長・本部に共通）

- 発注が、担当者の経験と勘に頼られる（属人化）。
- 欠品による機会損失と、過剰在庫による廃棄が、どちらも起きる。
- 欠品した日は、売れた実績が残らず、予測が需要を低く見積もるおそれがある。

## このアプリへの入力

- **質問の切り口:** 時間帯・曜日・商品（売れ筋・死に筋）・店舗。`plan.md` の切り口と合う。
- **指標:** 客数・客単価・在庫回転率・販売率が、よく見る数字として出てくる。`plan.md` のデータの項目に、客数・客単価はまだない。2-3 で入れるかを決める。
- **困りごと:** 手作業の集計、データの分散、集計の属人化は、`plan.md` の困りごと（集計し直す手間）と合う。
- **欠品:** 欠品日の売上が実績に残らない点は、2-3 の合成データの規則（欠品）と、予測の扱いで考える。

## 参照元

調査日は 2026-12-09。主張ごとではなく、節ごとに並べる。

**店長**

- [Shopify: retail metrics](https://www.shopify.com/ae/blog/retail-metrics)
- [Shopify: pos report](https://www.shopify.com/ca/blog/pos-report)
- [Shopify: retail problems and solutions](https://www.shopify.com/blog/retail-problems-and-solutions)
- [マネーフォワード（飲食店向けの記事）](https://biz.moneyforward.com/restaurant/basic/1994/)
- [Kissflow](https://kissflow.com/solutions/retail/how-administrative-burden-is-hurting-store-managers-and-retail-productivity/)
- [Shoplworks](https://www.shoplworks.com/en/blog-insight/why-companies-excel-elimination-jun)

**本部の分析担当**

- [aurant-technologies のガイド](https://aurant-technologies.com/blog/utilization-strategy-sales-3323/)
- [求人票（Senior Demand Planner）](https://jobs.disabilitytalent.org/jobs/486577104-senior-demand-planner)

**需要予測と発注**

- [NRI](https://www.nri.com/jp/service/solution/demand_forecast_auto_ordering.html)
- [PwC](https://www.pwc.com/jp/ja/knowledge/column/df/df-insights07.html)
