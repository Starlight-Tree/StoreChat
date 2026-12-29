import { useContext } from "react";
import type {
  ForecastAccuracyResult,
  InventoryResult,
  RankedProduct,
  RankingResult,
  RepeatResult,
  SpendResult,
  StockoutResult,
} from "@/lib/api";
import { formatAmount, formatDecimal, formatPercent, monthLabel } from "@/lib/format";
import { BarList } from "./bar-list";
import { CHART, DataTable, ResultCard, StoreScope } from "./result-card";

export function RankingResultView({ result }: { result: RankingResult }) {
  const largest = result.top[0]?.sales_amount ?? 0;
  const bars = (products: RankedProduct[]) =>
    products.map((product) => ({
      label: product.product_name,
      value: product.sales_amount,
      text: `${formatAmount(product.sales_amount)}円`,
    }));
  const rows = (name: string, products: RankedProduct[]) =>
    products.map((product, i) => [name, String(i + 1), product.product_name, formatAmount(product.sales_amount)]);
  return (
    <ResultCard
      rows={result.top.length + result.bottom.length}
      empty={result.top.length === 0}
      chart={
        // 2 つの目盛りをそろえて、差がそのまま見えるようにする
        <div className={CHART}>
          <BarList name="売れ筋の商品の棒グラフ" title="売れ筋（多い順）" bars={bars(result.top)} max={largest} />
          <BarList name="死に筋の商品の棒グラフ" title="死に筋（少ない順）" bars={bars(result.bottom)} max={largest} />
        </div>
      }
      table={
        <DataTable
          columns={[{ title: "区分" }, { title: "順位", number: true }, { title: "商品" }, { title: "売上（円）", number: true }]}
          rows={[...rows("売れ筋", result.top), ...rows("死に筋", result.bottom)]}
        />
      }
      basis={[`期間: ${result.period.from} 〜 ${result.period.to}`, "指標: 商品ごとの売上"]}
    />
  );
}

export function InventoryResultView({ result }: { result: InventoryResult }) {
  return (
    <ResultCard
      rows={result.rows.length}
      empty={result.rows.length === 0}
      chart={
        <BarList
          name="店舗別の在庫の回転率の棒グラフ"
          title="回転率"
          bars={result.rows.map((row) => ({
            label: row.store_name,
            value: row.turnover ?? 0,
            text: `${formatDecimal(row.turnover)} 回`,
          }))}
        />
      }
      table={
        <DataTable
          columns={[
            { title: "店舗" },
            { title: "販売数", number: true },
            { title: "平均在庫", number: true },
            { title: "回転率", number: true },
            { title: "販売率", number: true },
          ]}
          rows={result.rows.map((row) => [
            row.store_name,
            formatAmount(row.units_sold),
            formatAmount(Math.round(row.avg_stock)),
            formatDecimal(row.turnover),
            formatPercent(row.sell_through),
          ])}
        />
      }
      basis={[`月: ${monthLabel(result.month)}`, "回転率: 販売数 ÷ 平均在庫", "販売率: 販売数 ÷（販売数 ＋ 月末の在庫）"]}
    />
  );
}

export function StockoutResultView({ result }: { result: StockoutResult }) {
  const store = useContext(StoreScope);
  return (
    <ResultCard
      rows={result.rows.length}
      empty={result.rows.length === 0}
      chart={
        <BarList
          name="欠品が多い商品の棒グラフ"
          bars={result.rows.map((row) => ({
            label: row.product_name,
            value: row.stockout_days,
            text: `${row.stockout_days} 日`,
          }))}
        />
      }
      table={
        <DataTable
          columns={[{ title: "商品" }, { title: "欠品の日数", number: true }]}
          rows={result.rows.map((row) => [row.product_name, formatAmount(row.stockout_days)])}
        />
      }
      basis={[`月: ${monthLabel(result.month)}`, store ? "欠品の日数: 欠品した日の数" : "欠品の日数: 全店舗の、欠品した日の合計"]}
    />
  );
}

export function SpendResultView({ result }: { result: SpendResult }) {
  const yen = (value?: number) => (value === undefined ? "—" : `${formatAmount(Math.round(value))}円`);
  return (
    <ResultCard
      rows={result.rows.length}
      empty={result.rows.length === 0}
      chart={
        <BarList
          name="店舗別の客単価の棒グラフ"
          title="客単価"
          bars={result.rows.map((row) => ({ label: row.store_name, value: row.avg_spend ?? 0, text: yen(row.avg_spend) }))}
        />
      }
      table={
        <DataTable
          columns={[
            { title: "店舗" },
            { title: "客数", number: true },
            { title: "売上（円）", number: true },
            { title: "客単価", number: true },
          ]}
          rows={result.rows.map((row) => [
            row.store_name,
            formatAmount(row.customers),
            formatAmount(row.sales_amount),
            yen(row.avg_spend),
          ])}
        />
      }
      basis={[`月: ${monthLabel(result.month)}`, "客単価: 売上 ÷ 客数"]}
    />
  );
}

export function RepeatResultView({ result }: { result: RepeatResult }) {
  return (
    <ResultCard
      rows={result.rows.length}
      empty={result.rows.length === 0}
      chart={
        <BarList
          name="地域別のリピート率の棒グラフ"
          title="リピート率"
          max={1}
          bars={result.rows.map((row) => ({
            label: row.region_name,
            value: row.repeat_rate ?? 0,
            text: formatPercent(row.repeat_rate),
          }))}
        />
      }
      table={
        <DataTable
          columns={[
            { title: "地域" },
            { title: "来店した会員", number: true },
            { title: "2 回以上", number: true },
            { title: "リピート率", number: true },
          ]}
          rows={result.rows.map((row) => [
            row.region_name,
            formatAmount(row.visiting_members),
            formatAmount(row.repeat_members),
            formatPercent(row.repeat_rate),
          ])}
        />
      }
      basis={[`月: ${monthLabel(result.month)}`, "リピート率: 2 回以上来た会員 ÷ 来た会員"]}
    />
  );
}

export function AccuracyResultView({ result }: { result: ForecastAccuracyResult }) {
  const { accuracy } = result;
  const values = [
    { label: "この予測", value: accuracy.score },
    { label: "7 日前の値を使う場合", value: accuracy.baseline_score },
  ];
  return (
    <ResultCard
      rows={values.length}
      chart={
        <BarList
          name="予測の当たり具合の棒グラフ"
          title="誤差の大きさ（短いほど当たる）"
          bars={values.map((item) => ({ ...item, text: formatDecimal(item.value) }))}
        />
      }
      table={
        <DataTable
          columns={[{ title: "方法" }, { title: "誤差の大きさ（RMSSE）", number: true }]}
          rows={values.map((item) => [item.label, formatDecimal(item.value)])}
        />
      }
      basis={[
        `比べた期間: ${accuracy.period.from} 〜 ${accuracy.period.to}`,
        `商品: ${formatAmount(result.products)} 件の平均`,
        "指標: RMSSE（小さいほど当たる）",
      ]}
    />
  );
}
