import type { SalesResult } from "@/lib/api";
import { cellText, comparedName, comparisonName, dimensionName, formatAmount, formatPercent } from "@/lib/format";
import { DataTable, ResultCard } from "./result-card";
import { SalesChart } from "./sales-chart";

export function SalesResultView({ result }: { result: SalesResult }) {
  const basis = [
    `期間: ${result.period.from} 〜 ${result.period.to}`,
    "指標: 売上",
    `切り口: ${result.group_by.map((dimension) => dimensionName[dimension]).join("・")}`,
  ];
  if (result.compare && result.compare_period) {
    basis.push(`${comparedName[result.compare]}: ${result.compare_period.from} 〜 ${result.compare_period.to}`);
  }
  return (
    <ResultCard
      empty={result.rows.length === 0}
      chart={<SalesChart result={result} />}
      table={<SalesTable result={result} />}
      basis={basis}
    />
  );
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
      ? [row.compare_amount === undefined ? "—" : formatAmount(row.compare_amount), formatPercent(row.ratio)]
      : []),
  ]);
  return <DataTable columns={columns} rows={rows} />;
}
