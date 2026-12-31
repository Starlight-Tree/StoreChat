"use client";

import { Area, ComposedChart, Line, ReferenceArea, ReferenceDot, XAxis, YAxis } from "recharts";
import { dayLabel } from "@/lib/format";
import { addDays, daysUntilStockout, forecastPoints, mergePoints, trendLabel, type TrendPoint } from "@/lib/stock-trend";
import { ChartContainer, ChartTooltip, type ChartConfig } from "./ui/chart";

export const TREND_CONFIG: ChartConfig = {
  actual: { label: "在庫", color: "var(--chart-1)" },
  projected: { label: "予測", color: "var(--muted-foreground)" },
  rop: { label: "発注点", color: "var(--destructive)" },
  safety: { label: "安全在庫", color: "var(--muted-foreground)" },
  received: { label: "入荷", color: "var(--chart-2)" },
  sold: { label: "販売実績", color: "var(--category-3)" },
};

type SwatchKind = "actual" | "projected" | "rop" | "period" | "stockout";

export function TrendSwatch({ kind }: { kind: SwatchKind }) {
  if (kind === "period") return <span className="inline-block h-2.5 w-4 rounded-[2px] border border-border bg-muted" />;
  if (kind === "stockout") return <span className="inline-block size-2.5 rounded-full bg-destructive" />;
  if (kind === "rop") {
    return (
      <svg width="18" height="10" aria-hidden="true" className="inline-block">
        <rect x="1" y="3" width="16" height="7" fill="var(--destructive)" fillOpacity="0.13" />
        <line x1="1" y1="3" x2="17" y2="3" strokeWidth="1.5" stroke="var(--destructive)" />
      </svg>
    );
  }
  return (
    <svg width="18" height="8" aria-hidden="true" className="inline-block">
      <line
        x1="1" y1="4" x2="17" y2="4" strokeWidth="2"
        stroke={kind === "actual" ? "var(--chart-1)" : "var(--muted-foreground)"}
        strokeDasharray={kind === "projected" ? "3 3" : undefined}
      />
    </svg>
  );
}

/**
 * グラフの印の説明（行の小さなグラフと、過去の発注の日が無いときの在庫の推移のページで同じ）。
 * 過去の発注の日も描くグラフは、名前を線のそばに書くので、使わない（docs/adr/0091-past-order-points.md）
 */
export function TrendLegend({ historyDays }: { historyDays: number }) {
  const items: [SwatchKind, string][] = [
    ["actual", `在庫（直近 ${historyDays} 日）`],
    ["projected", "予測で引いた在庫"],
    ["rop", "発注点（日ごと）"],
    ["period", "次回発注の入荷まで"],
    ["stockout", "切れる日"],
  ];
  return (
    <div data-trend-legend className="mb-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12px] text-muted-foreground">
      {items.map(([kind, label]) => (
        <span key={kind} className="flex items-center gap-1.5">
          <TrendSwatch kind={kind} />
          {label}
        </span>
      ))}
    </div>
  );
}

/**
 * 発注点の行の、在庫の推移（docs/adr/0053-reorder-point.md・docs/adr/0065-stock-trend.md・docs/adr/0066-order-lead-time.md）。
 * 実線 = 直近の終わりの在庫、点線 = 次回発注の入荷の前の日までの、予測で引いた在庫（発注済みの数は、届く日に足す）。
 * 赤い線と帯 = 日ごとの発注点（入荷に向けて下がる）、灰色の背景 = 予測の期間（右端が次回発注の入荷）、赤い点 = 在庫が切れる日。
 */
export function StockTrend({
  name,
  asOf,
  until,
  stock,
  onOrder,
  reorderPoint,
  history,
  forecast,
  arrivals,
  reorderPoints,
}: {
  name: string;
  asOf: string;
  /** 次回発注の入荷の日 */
  until: string;
  stock: number;
  onOrder: number;
  reorderPoint: number;
  history: number[];
  forecast: number[];
  arrivals: number[];
  reorderPoints: number[];
}) {
  const past = history.map((value, i) => ({ x: i - (history.length - 1), actual: value }));
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals);
  const data = mergePoints(past, ahead);
  const delivery = forecast.length + 1;
  const first = history.length > 0 ? -(history.length - 1) : 0;
  const top = Math.max(reorderPoint, stock, ...history, ...ahead.map((point) => point.projected ?? 0), 1) * 1.15;
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  const label = trendLabel(name, stock, onOrder, `発注点 ${reorderPoint.toFixed(1)}`, until);

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={TREND_CONFIG} className="aspect-auto h-14 w-[180px] justify-start">
        <ComposedChart data={data} accessibilityLayer={false} margin={{ top: 6, right: 6, bottom: 2, left: 6 }}>
          <XAxis type="number" dataKey="x" domain={[first, delivery]} hide />
          <YAxis domain={[0, top]} hide />
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={1.5} fill="var(--color-rop)" fillOpacity={0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="3 3" dot={false} isAnimationActive={false} connectNulls={false} />
          <ReferenceDot x={0} y={stock} r={4} fill="var(--color-actual)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
          {stockout !== undefined && (
            <ReferenceDot x={stockout} y={0} r={4} fill="var(--destructive)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
          )}
          <ChartTooltip
            isAnimationActive={false}
            cursor={{ stroke: "var(--input)" }}
            content={({ active, payload }) => {
              const point = payload?.[0]?.payload as TrendPoint | undefined;
              if (!active || !point) return null;
              const forecasted = point.x > 0;
              return (
                <div className="rounded-md border bg-popover px-2 py-1 text-[12px] text-popover-foreground shadow-md">
                  {dayLabel(addDays(asOf, point.x))} {forecasted ? "予測" : "在庫"} {Math.round((point.actual ?? point.projected ?? 0) * 10) / 10} 個
                  {point.arriving !== undefined && <span className="ml-1.5 text-muted-foreground">（届く +{point.arriving}）</span>}
                  {point.rop !== undefined && <span className="ml-1.5 text-muted-foreground">発注点 {point.rop.toFixed(1)}</span>}
                </div>
              );
            }}
          />
        </ComposedChart>
      </ChartContainer>
    </div>
  );
}
