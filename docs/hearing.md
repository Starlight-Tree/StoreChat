# ヒアリング記録

実際の利用者には聞けていないので、公開情報で代えた（調査日 2026-12-09）。参照元の多くは、ツールを売る会社のブログや解説で、独立した調査は見つからなかった。数字や効果は、主張として読む。

## 店長

- **見ているデータ:** 売上、客数、客単価（売上÷客数）、時間帯・曜日別の実績、売れ筋・死に筋の商品、在庫と在庫回転率、販売率（期間の販売数を、手元の在庫と比べる）。
- **使う道具:** POS のレポート（売上合計、割引、返品、スタッフ別の日次売上など）と、スプレッドシート（日次の売上報告やチェックリストを回している例がある）。
- **困りごと:**
  - 日々の事務作業が多く、売り場の仕事に手が回らない。
  - データが、個人のパソコン・共有フォルダ・メールの添付に散らばる。
  - 店舗ごとにレポートの形式がそろわず、本部が提出状況を手で追う。

## 本部の分析担当

- **見ているデータ:** 店舗別・商品別の売上、在庫水準・入荷・必要量、需要の傾向、予測の精度。
- **使う道具:** Excel、SQL、BI ツール。求人票でも、SQL と BI でのデータ抽出が求められている。
- **困りごと:**
  - CSV を手作業で取り出し、Excel で数時間かけて集計する。店舗や商品が増えると限界になる。
  - データが分かれていて、更新が遅れる。VBA や Power Query の集計が、作った人にしか分からなくなる。
  - 臨時の集計依頼が、定例の予測作業に上乗せされる。

## 需要予測と発注（2 人に共通）

- 発注が、担当者の経験と勘に頼られる。
- 欠品による機会損失と、過剰在庫による廃棄が、どちらも起きる。
- 欠品した日は、売れた実績が残らず、予測が需要を低く見積もるおそれがある。

## アプリへの反映

機能の No. は、[要件定義](requirements.md)。

| 分かったこと | 反映先 |
|---|---|
| 手作業の集計、データの分散、人に頼る集計 | 企画書の困りごと（集計のやり直し） |
| 見る切り口は、時間帯・曜日・商品・店舗 | 集計の切り口（D-03）。曜日は入れていない |
| よく見る数字は、売れ筋・死に筋、客数・客単価、在庫回転率・販売率 | ランキング（D-10）、顧客の集計（D-08）、在庫の集計（D-07） |
| 発注が、経験と勘に頼られる | 予測（D-05） |
| 欠品の日は、売上が実績に残らない | 合成データの欠品の規則と、予測の評価（[データ設計](data-design.md)） |

## 参照元

節ごとに並べる。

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
