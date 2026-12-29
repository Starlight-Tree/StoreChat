import type { SalesResult } from "@/lib/api";
import { cellText, comparedName, comparisonName, dimensionName, formatAmount, formatGrowth } from "@/lib/format";
import { BarList } from "./bar-list";
import { DataTable, ResultCard } from "./result-card";
import { SalesChart } from "./sales-chart";

export function SalesResultView({ result }: { result: SalesResult }) {
  const basis = [
    ...(result.product_filter ? [`商品: ${result.product_filter.label}`] : []),
    `期間: ${result.period.from} 〜 ${result.period.to}`,
    "指標: 売上",
    `切り口: ${result.group_by.map((dimension) => dimensionName[dimension]).join("・")}`,
  ];
  if (result.compare && result.compare_period) {
    basis.push(`${comparedName[result.compare]}: ${result.compare_period.from} 〜 ${result.compare_period.to}`);
  }
  return (
    <ResultCard
      rows={result.rows.length}
      empty={result.rows.length === 0}
      chart={result.group_by.includes("product") ? <ProductBars result={result} /> : <SalesChart result={result} />}
      table={<SalesTable result={result} />}
      basis={basis}
    />
  );
}

// 商品は数が多いので、横向きの棒にして、売上の多い順に一部だけ出す
const SHOWN_PRODUCTS = 20;

function ProductBars({ result }: { result: SalesResult }) {
  const compare = result.compare;
  const bars = [...result.rows]
    .sort((a, b) => b.sales_amount - a.sales_amount)
    .slice(0, SHOWN_PRODUCTS)
    .map((row) => ({
      label: result.group_by.map((dimension) => cellText(row, dimension)).join(" "),
      value: row.sales_amount,
      text: `${formatAmount(row.sales_amount)}円${compare ? `（${comparisonName[compare]} ${formatGrowth(row.ratio)}）` : ""}`,
    }));
  const title =
    result.rows.length > SHOWN_PRODUCTS
      ? `売上の多い ${SHOWN_PRODUCTS} 件（全部の ${formatAmount(result.rows.length)} 件は「表」で見られます）`
      : undefined;
  return <BarList name="商品別の売上の棒グラフ" title={title} bars={bars} />;
}

function SalesTable({ result }: { result: SalesResult }) {
  const compare = result.compare;
  const columns = [
    ...result.group_by.map((dimension) => ({ title: dimensionName[dimension] })),
    { title: "売上（円）", number: true },
    ...(compare
      ? [
          { title: `${comparedName[compare]}（円）`, number: true },
          { title: comparisonName[compare], number: true },
        ]
      : []),
  ];
  const rows = result.rows.map((row) => [
    ...result.group_by.map((dimension) => cellText(row, dimension)),
    formatAmount(row.sales_amount),
    ...(compare
      ? [row.compare_amount === undefined ? "—" : formatAmount(row.compare_amount), formatGrowth(row.ratio)]
      : []),
  ]);
  return <DataTable columns={columns} rows={rows} />;
}
