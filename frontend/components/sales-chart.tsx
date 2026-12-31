import { Fragment, useContext } from "react";
import { Bar, BarChart, CartesianGrid, Line, LineChart, XAxis, YAxis } from "recharts";
import type { SalesDimension, SalesResult, SalesRow } from "@/lib/api";
import { axisFor, cellText, comparedName, comparisonName, dimensionName, formatAmount, formatGrowth, inMan, lineAxisFor, monthLabel } from "@/lib/format";
import { NamedBar } from "./named-bar";
import { KEY } from "./report-parts";
import { CHART, InPanel } from "./result-card";
import { dot } from "./trend-chart";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";

type Panel = { title: string; rows: SalesRow[] };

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

/** 横軸の 1 か所の文字。名前の下に、小さい 2 行目（前年同月比か、年）を書く */
type TickText = { name: string; sub?: string };

/** 増減の字の色。符号でも分かるので、色だけに頼らない */
const subColor = (sub: string) => (sub.startsWith("+") ? "fill-up" : sub.startsWith("-") ? "fill-down" : "fill-muted-foreground");

/** 横軸の文字。2 行目があるときは、軸の高さ（TICK_HEIGHT）も増やす */
function Tick({ x, y, index = 0, texts }: { x?: number | string; y?: number | string; index?: number; texts: TickText[] }) {
  const { name, sub } = texts[index] ?? { name: "" };
  return (
    <text x={x} y={y} textAnchor="middle" className="fill-foreground">
      <tspan x={x} dy="0.71em">
        {name}
      </tspan>
      {sub && (
        <tspan x={x} dy="1.45em" className={`text-[11px] tabular-nums ${subColor(sub)}`}>
          {sub}
        </tspan>
      )}
    </text>
  );
}
const TICK_HEIGHT = { one: 22, two: 38 };

/**
 * 月だけで分けた売上（docs/adr/0084-verified-questions.md）。動きを読む図なので、折れ線にして、縦軸は 0 から始めない。線と点は、レポートの月別のグラフと同じ。
 * 年は、最初の月と 1 月の下にだけ書く
 */
function MonthlyLine({ rows }: { rows: SalesRow[] }) {
  const inPanel = useContext(InPanel);
  const months = rows.map((row) => row.month ?? "");
  const data = rows.map((row, i) => {
    const label = monthLabel(months[i]!);
    return { label, now: row.sales_amount, point: `${label} ${formatAmount(row.sales_amount)}円` };
  });
  const texts = months.map((month, i) => ({ name: `${Number(month.slice(5))}月`, // パネルでは月の間が狭く、隣り合う年（12 月と 1 月）が重なるので、1 月にだけ書く
    sub: (i === 0 && !(inPanel && months[1]?.endsWith("-01"))) || month.endsWith("-01") ? `${month.slice(0, 4)}年` : undefined }));
  const axis = lineAxisFor(data.map(({ now }) => now));
  return (
    <div className={CHART} role="img" aria-label="月別の売上の折れ線グラフ">
      <div className="text-[12px] text-muted-foreground">売上（{axis.unitName}）</div>
      <ChartContainer config={{ now: { label: "売上", color: "var(--chart-1)" } }} className="aspect-auto h-48 w-full justify-start">
        <LineChart data={data} accessibilityLayer={false} margin={{ top: 8, right: 0, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" interval={0} height={TICK_HEIGHT.two} tickLine={false} axisLine={{ stroke: "var(--input)" }} padding={inPanel ? { left: 12, right: 12 } : { left: 24, right: 24 }} tick={<Tick texts={texts} />} />
          <YAxis width={inPanel ? 32 : 48} domain={[axis.min, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / axis.unit)} />
          <ChartTooltip
            cursor={{ stroke: "var(--input)", strokeDasharray: "2 2" }}
            isAnimationActive={false}
            content={<ChartTooltipContent formatter={(value) => <span>売上: {formatAmount(Number(value))}円</span>} />}
          />
          <Line dataKey="now" type="linear" stroke="var(--color-now)" strokeWidth={2} dot={dot(3, true)} activeDot={{ r: 4 }} isAnimationActive={false} />
        </LineChart>
      </ChartContainer>
    </div>
  );
}

export function SalesChart({ result }: { result: SalesResult }) {
  const inPanel = useContext(InPanel);
  if (result.group_by.length === 1 && result.group_by[0] === "month" && !result.compare && result.rows.length > 1) return <MonthlyLine rows={result.rows} />;
  return inPanel ? <PanelBars result={result} /> : <SalesBars result={result} />;
}

/** 会話のパネル（幅 440px）の棒。縦の棒だと名前が重なるので、横にして、名前・棒・前年比（比べないときは金額）を 1 行に並べる */
function PanelBars({ result }: { result: SalesResult }) {
  const { panelBy, barBy } = layoutOf(result.group_by);
  const axis = axisFor(Math.max(...result.rows.flatMap((row) => [row.sales_amount, row.compare_amount ?? 0])));
  const width = (amount: number) => ({ width: `${(amount / axis.max) * 100}%` });
  const names = result.group_by.map((dimension) => `${dimensionName[dimension]}別`).join("・");
  const now = result.compare ? monthLabel(result.period.from.slice(0, 7)) : "売上";
  return (
    <div className="flex flex-col gap-2.5 text-[12px]" role="img" aria-label={`${names}の売上の棒グラフ`}>
      {result.compare && result.compare_period && (
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          <span className={`${KEY} before:bg-chart-1`}>{now}</span>
          <span className={`${KEY} before:bg-chart-2`}>
            {comparedName[result.compare]}（{monthLabel(result.compare_period.from.slice(0, 7))}）
          </span>
        </div>
      )}
      <div className="flex justify-between text-muted-foreground">
        <span>売上（{axis.unitName}）</span>
        {result.compare && <span>右は、{comparisonName[result.compare]}</span>}
      </div>
      {panelsOf(result.rows, panelBy).map((panel) => (
        <div key={panel.title}>
          {panel.title && <div className="mb-1.5 text-[13px] font-bold">{panel.title}</div>}
          <div className="grid grid-cols-[fit-content(8rem)_minmax(0,1fr)_auto] items-center gap-x-3">
            {panel.rows.map((row) => {
              const label = barBy.map((dimension) => cellText(row, dimension)).join(" ");
              const growth = result.compare ? formatGrowth(row.ratio) : undefined;
              return (
                <Fragment key={label}>
                  <span className="truncate leading-[22px] text-foreground" title={label}>
                    {label}
                  </span>
                  <span className="flex flex-col gap-0.5">
                    <span className={`rounded-r-[2px] bg-chart-1 ${result.compare ? "h-1.5" : "h-3"}`} style={width(row.sales_amount)} title={`${now}: ${formatAmount(row.sales_amount)}円`} />
                    {result.compare && <span className="h-1.5 rounded-r-[2px] bg-chart-2" style={width(row.compare_amount ?? 0)} title={`${comparedName[result.compare]}: ${formatAmount(row.compare_amount ?? 0)}円`} />}
                  </span>
                  <span className={`text-right tabular-nums ${growth?.startsWith("+") ? "text-up" : growth?.startsWith("-") ? "text-down" : "text-foreground"}`}>{growth ?? `${inMan(row.sales_amount)} 万円`}</span>
                </Fragment>
              );
            })}
            <span className="col-start-2 mt-1 flex justify-between border-t border-border pt-1 text-[11px] text-muted-foreground tabular-nums">
              {axis.ticks.map((tick) => (
                <span key={tick}>{formatAmount(tick / axis.unit)}</span>
              ))}
            </span>
          </div>
        </div>
      ))}
    </div>
  );
}

function SalesBars({ result }: { result: SalesResult }) {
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
        <div className="col-span-full flex gap-5 text-[12px]">
          <span className={`${KEY} before:bg-chart-1`}>{monthLabel(result.period.from.slice(0, 7))}</span>
          <span className={`${KEY} before:bg-chart-2`}>
            {comparedName[result.compare]}（{monthLabel(result.compare_period.from.slice(0, 7))}）
          </span>
          <span className="ml-auto text-muted-foreground">名前の下は、{comparisonName[result.compare]}</span>
        </div>
      )}
      <div className="col-span-full text-[12px] text-muted-foreground">売上（{axis.unitName}）</div>
      {panels.map((panel) => (
        <div key={panel.title}>
          {panel.title && <div className="mb-3.5 text-[13px] font-bold">{panel.title}</div>}
          <ChartContainer config={config} className={`aspect-auto w-full justify-start ${result.compare ? "h-40" : "h-36"}`}>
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
              <XAxis
                dataKey="label"
                interval={0}
                height={result.compare ? TICK_HEIGHT.two : TICK_HEIGHT.one}
                tickLine={false}
                axisLine={{ stroke: "var(--input)" }}
                tick={<Tick texts={panel.rows.map((row) => ({ name: label(row, barBy), sub: result.compare ? formatGrowth(row.ratio) : undefined }))} />}
              />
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
