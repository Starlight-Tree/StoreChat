import { Bar, BarChart, CartesianGrid, Rectangle, XAxis, YAxis, type BarShapeProps } from "recharts";
import type { SalesDimension, SalesResult, SalesRow } from "@/lib/api";
import { axisFor, cellText, comparedName, dimensionName, formatAmount, monthLabel } from "@/lib/format";
import { CHART } from "./result-card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";

type Panel = { title: string; rows: SalesRow[] };

// 凡例の印（四角）
const KEY = "before:mr-1.5 before:inline-block before:size-3 before:rounded-[3px] before:align-[-1px] before:content-['']";

/** 棒 1 組ぶんのデータ。bar は「切り口 金額円」で、描いた棒にも持たせる（表と照らせるように） */
type Point = { label: string; now: number; before?: number; bar: string };

/** いまの値の棒。組の名前と値を、要素にも持たせる */
function NamedBar(props: BarShapeProps) {
  return (
    <g data-bar={(props.payload as Point).bar}>
      <Rectangle {...props} />
    </g>
  );
}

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
  const config: ChartConfig = {
    now: { label: result.compare ? monthLabel(result.period.from.slice(0, 7)) : "売上", color: "var(--chart-1)" },
    before: { label: result.compare ? comparedName[result.compare] : "", color: "var(--chart-2)" },
  };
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
          <ChartContainer
            config={config}
            className="aspect-auto h-36 w-full justify-start [&_.recharts-xAxis_.recharts-cartesian-axis-tick_text]:fill-foreground"
          >
            <BarChart
              data={panel.rows.map((row) => ({
                label: label(row, barBy),
                now: row.sales_amount,
                before: result.compare ? (row.compare_amount ?? 0) : undefined,
                bar: `${label(row, result.group_by)} ${formatAmount(row.sales_amount)}円`,
              }))}
              accessibilityLayer={false}
              margin={{ top: 8, right: 0, bottom: 0, left: 0 }}
              barGap={2}
              barCategoryGap="10%"
            >
              <CartesianGrid vertical={false} stroke="var(--border)" />
              <XAxis dataKey="label" interval={0} height={22} tickLine={false} axisLine={{ stroke: "var(--input)" }} />
              <YAxis width={48} domain={[0, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / axis.unit)} />
              <ChartTooltip
                cursor={{ fill: "var(--tag)" }}
                isAnimationActive={false}
                content={
                  <ChartTooltipContent
                    formatter={(value, name) => (
                      <span>
                        {config[String(name)]?.label}: {formatAmount(Number(value))}円
                      </span>
                    )}
                  />
                }
              />
              <Bar dataKey="now" fill="var(--color-now)" maxBarSize={24} radius={[4, 4, 0, 0]} isAnimationActive={false} shape={NamedBar} />
              {result.compare && <Bar dataKey="before" fill="var(--color-before)" maxBarSize={24} radius={[4, 4, 0, 0]} isAnimationActive={false} />}
            </BarChart>
          </ChartContainer>
        </div>
      ))}
    </div>
  );
}
