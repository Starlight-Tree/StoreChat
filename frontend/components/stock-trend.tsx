"use client";

import { Area, ComposedChart, Line, ReferenceArea, ReferenceDot, XAxis, YAxis } from "recharts";
import { dayLabel } from "@/lib/format";
import { ChartContainer, ChartTooltip, type ChartConfig } from "./ui/chart";

/** グラフの 1 点。x は最後の日（今日）から何日後か（過去は負） */
export type TrendPoint = { x: number; actual?: number; projected?: number; rop?: number; safety?: number; received?: number; arriving?: number };

export const TREND_CONFIG: ChartConfig = {
  actual: { label: "在庫", color: "var(--chart-1)" },
  projected: { label: "予測", color: "var(--muted-foreground)" },
  rop: { label: "発注点", color: "var(--destructive)" },
  safety: { label: "安全在庫", color: "var(--destructive)" },
};

/** asOf（YYYY-MM-DD）の days 日後の日付（YYYY-MM-DD） */
export function addDays(asOf: string, days: number): string {
  const date = new Date(`${asOf}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

/** from から to まで何日か（YYYY-MM-DD どうし） */
export function daysBetween(from: string, to: string): number {
  return Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);
}

/**
 * 今の在庫に、届く数（arrivals。予測と同じ日の並びで、その日の朝に届く）を足しながら予測を引いていき、
 * その日の需要が残りを超える日（今日から何日後か）。超えなければ undefined（docs/adr/0066-order-lead-time.md）
 */
export function daysUntilStockout(stock: number, forecast: number[], arrivals: number[] = []): number | undefined {
  let left = stock;
  for (const [i, units] of forecast.entries()) {
    left += arrivals[i] ?? 0;
    if (units > left) return i + 1;
    left -= units;
  }
  return undefined;
}

/** グラフの名前。「<店舗>の<商品> の在庫の推移。今 n 個（・発注済み n 個）、発注点 n、<日> の入庫まで」 */
export function trendLabel(name: string, stock: number, onOrder: number, reorderPoint: number | undefined, until: string): string {
  const now = `今 ${stock} 個${onOrder > 0 ? `・発注済み ${onOrder} 個` : ""}`;
  const point = reorderPoint === undefined ? "" : `、発注点 ${reorderPoint.toFixed(1)}`;
  return `${name} の在庫の推移。${now}${point}、${dayLabel(until)} の入庫まで`;
}

/** 在庫の推移のページの URL（docs/adr/0065-stock-trend.md） */
export function itemHref(storeId: number, productId: number): string {
  return `/reports/stock/${storeId}/${productId}`;
}

/**
 * 今日から次に発注できる入庫の前の日までの点（x = 0〜予測の日数）。予測で引いた在庫（届く日は、発注済みの数を足す。0 より下には描かない）と、
 * 日ごとの発注点。予測の期間がない組は、発注点を描かない。
 */
export function forecastPoints(stock: number, forecast: number[], reorderPoints: number[], arrivals: number[] = []): TrendPoint[] {
  let left = stock;
  const points: TrendPoint[] = [{ x: 0, projected: stock, rop: forecast.length > 0 ? reorderPoints[0] : undefined }];
  forecast.forEach((units, i) => {
    const arriving = arrivals[i] ?? 0;
    left = Math.max(0, left + arriving - units);
    points.push({ x: i + 1, projected: left, rop: reorderPoints[i + 1], arriving: arriving > 0 ? arriving : undefined });
  });
  return points;
}

/** 過去の点と、今日から先の点を、x ごとに 1 つにまとめる（今日の点は、両方の値を持つ） */
export function mergePoints(past: TrendPoint[], ahead: TrendPoint[]): TrendPoint[] {
  const points = new Map<number, TrendPoint>();
  for (const point of [...past, ...ahead]) points.set(point.x, { ...points.get(point.x), ...point });
  return [...points.values()].sort((a, b) => a.x - b.x);
}

type SwatchKind = "actual" | "projected" | "rop" | "orderLevel" | "orderDot" | "safety" | "period" | "stockout";

export function TrendSwatch({ kind }: { kind: SwatchKind }) {
  if (kind === "period") return <span className="inline-block h-2.5 w-4 rounded-[2px] border border-border bg-muted" />;
  if (kind === "stockout") return <span className="inline-block size-2.5 rounded-full bg-destructive" />;
  if (kind === "orderDot") return <span className="inline-block size-2.5 rounded-full border-2 border-[var(--chart-1)]" />;
  if (kind === "orderLevel") {
    return (
      <svg width="18" height="8" aria-hidden="true" className="inline-block">
        <line x1="1" y1="4" x2="17" y2="4" strokeWidth="1.5" stroke="var(--destructive)" />
      </svg>
    );
  }
  if (kind === "safety") {
    return (
      <svg width="18" height="10" aria-hidden="true" className="inline-block">
        <rect x="1" y="2" width="16" height="8" fill="var(--destructive)" fillOpacity="0.24" />
        <line x1="1" y1="2" x2="17" y2="2" strokeWidth="1" strokeDasharray="3 2" stroke="var(--destructive)" />
      </svg>
    );
  }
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

/** グラフの印の説明（行の小さなグラフと、在庫の推移のページで同じ）。orders は、過去の発注の日も描くグラフ（docs/adr/0091-past-order-points.md） */
export function TrendLegend({ historyDays, orders = false }: { historyDays: number; orders?: boolean }) {
  const items: [SwatchKind, string][] = [
    ["actual", `在庫（直近 ${historyDays} 日）`],
    ["projected", "予測で引いた在庫"],
    ...(orders
      ? ([["orderLevel", "発注の日の発注点"], ["orderDot", "発注の日の在庫 ＋ 発注済み"], ["safety", "安全在庫"]] satisfies [SwatchKind, string][])
      : ([["rop", "発注点（日ごと）"]] satisfies [SwatchKind, string][])),
    ["period", "次に発注できる入庫まで"],
    ["stockout", orders ? "在庫が切れた日・切れる日" : "切れる日"],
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
 * 実線 = 直近の終わりの在庫、点線 = 次に発注できる入庫の前の日までの、予測で引いた在庫（発注済みの数は、届く日に足す）。
 * 赤い線と帯 = 日ごとの発注点（入庫に向けて下がる）、灰色の背景 = 予測の期間（右端が次に発注できる入庫）、赤い点 = 在庫が切れる日。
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
  /** 次に発注できる入庫の日 */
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
  const label = trendLabel(name, stock, onOrder, reorderPoint, until);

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
