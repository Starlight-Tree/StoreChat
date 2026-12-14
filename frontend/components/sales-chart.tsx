import type { SalesDimension, SalesResult, SalesRow } from "@/lib/api";
import { axisFor, cellText, comparedName, dimensionName, formatAmount, monthLabel } from "@/lib/format";
import { CHART } from "./result-card";

type Panel = { title: string; rows: SalesRow[] };

// 凡例の印（四角）
const KEY = "before:mr-1.5 before:inline-block before:size-3 before:rounded-[3px] before:align-[-1px] before:content-['']";
const BAR = "w-6 max-w-[45%] rounded-t-[4px]";

// 段に分ける切り口と、棒 1 本ずつの切り口。月があれば月を段にし、なければ最後の切り口を棒にする。
// 店舗は 10 あるので、色ではなく名前で区別する
function layoutOf(groupBy: SalesDimension[]) {
  if (groupBy.length === 1) return { panelBy: [], barBy: groupBy };
  if (groupBy.includes("month")) {
    return { panelBy: ["month" as const], barBy: groupBy.filter((dimension) => dimension !== "month") };
  }
  return { panelBy: groupBy.slice(0, -1), barBy: groupBy.slice(-1) };
}

function panelsOf(rows: SalesRow[], panelBy: SalesDimension[]): Panel[] {
  const panels = new Map<string, SalesRow[]>();
  const ordered = panelBy.includes("month") ? [...rows].sort((a, b) => (a.month ?? "").localeCompare(b.month ?? "")) : rows;
  for (const row of ordered) {
    const title = panelBy.map((dimension) => cellText(row, dimension)).join(" ");
    panels.set(title, [...(panels.get(title) ?? []), row]);
  }
  return [...panels].map(([title, grouped]) => ({ title, rows: grouped }));
}

export function SalesChart({ result }: { result: SalesResult }) {
  const { panelBy, barBy } = layoutOf(result.group_by);
  const axis = axisFor(Math.max(...result.rows.flatMap((row) => [row.sales_amount, row.compare_amount ?? 0])));
  const names = result.group_by.map((dimension) => `${dimensionName[dimension]}別`).join("・");
  const label = (row: SalesRow, dimensions: SalesDimension[]) =>
    dimensions.map((dimension) => cellText(row, dimension)).join(" ");
  const panels = panelsOf(result.rows, panelBy);
  // 段が多く、1 段の棒が少ないときは、2 列に並べて短くする
  const twoColumns = panels.length > 4 && panels.every((panel) => panel.rows.length <= 7);

  return (
    <div className={twoColumns ? "grid grid-cols-2 gap-5" : CHART} role="img" aria-label={`${names}の売上の棒グラフ`}>
      {result.compare && result.compare_period && (
        <div className="col-span-full flex gap-5 text-[13px]">
          <span className={`${KEY} before:bg-chart-1`}>{monthLabel(result.period.from.slice(0, 7))}</span>
          <span className={`${KEY} before:bg-chart-2`}>
            {comparedName[result.compare]}（{monthLabel(result.compare_period.from.slice(0, 7))}）
          </span>
        </div>
      )}
      <div className="col-span-full text-[13px] text-muted-foreground">売上（{axis.unitName}）</div>
      {panels.map((panel) => (
        <div key={panel.title}>
          {panel.title && <div className="mb-3.5 text-[14px] font-bold">{panel.title}</div>}
          <div className="relative ml-10 h-30">
            {axis.ticks.map((tick) => (
              <div key={tick} className="absolute inset-x-0 h-px bg-border" style={{ bottom: `${(tick / axis.max) * 100}%` }}>
                <span className="absolute -top-2.5 right-[calc(100%+8px)] text-[12px] leading-5 text-muted-foreground">{formatAmount(tick / axis.unit)}</span>
              </div>
            ))}
            <div className="absolute inset-0 flex border-b border-input">
              {panel.rows.map((row) => {
                const now = `${label(row, result.group_by)} ${formatAmount(row.sales_amount)}円`;
                const before =
                  result.compare && row.compare_amount !== undefined
                    ? `（${comparedName[result.compare]} ${formatAmount(row.compare_amount)}円）`
                    : "";
                return (
                  // 棒より広い範囲で、値の吹き出しが出る
                  <div key={now} className="flex flex-1 items-end justify-center hover:bg-tag" data-bar={now} title={`${now}${before}`}>
                    <div className={`${BAR} bg-chart-1`} style={{ height: `${(row.sales_amount / axis.max) * 100}%` }} />
                    {result.compare && (
                      <div className={`${BAR} ml-0.5 bg-chart-2`} style={{ height: `${((row.compare_amount ?? 0) / axis.max) * 100}%` }} />
                    )}
                  </div>
                );
              })}
            </div>
          </div>
          <div className="ml-10 flex">
            {panel.rows.map((row) => (
              <span key={label(row, barBy)} className="flex-1 pt-1 text-center text-[12px] leading-[18px]">
                {label(row, barBy)}
              </span>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
