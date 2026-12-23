"use client";

import { Line, LineChart, ReferenceArea, ReferenceDot, XAxis, YAxis } from "recharts";
import { dayLabel } from "@/lib/format";
import { ChartContainer, ChartTooltip, type ChartConfig } from "./ui/chart";

type Point = { x: number; actual?: number; projected?: number };

const CONFIG: ChartConfig = {
  actual: { label: "在庫", color: "var(--chart-1)" },
  projected: { label: "予測", color: "var(--muted-foreground)" },
};

/** asOf（YYYY-MM-DD）の days 日後の日付（YYYY-MM-DD） */
export function addDays(asOf: string, days: number): string {
  const date = new Date(`${asOf}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

/** 予測を今の在庫から引いていき、需要の合計が在庫を超える日（今日から何日後か）。超えなければ undefined */
export function daysUntilStockout(stock: number, forecast: number[]): number | undefined {
  let demand = 0;
  for (const [i, units] of forecast.entries()) {
    demand += units;
    if (demand > stock) return i + 1;
  }
  return undefined;
}

/**
 * 発注点の行の、在庫の推移（docs/adr/0053-reorder-point.md）。
 * 実線 = 直近の終わりの在庫、点線 = 次の入庫の前の日までの、予測で引いた在庫。
 * 赤い帯 = 発注点より下、灰色の背景 = 予測の期間（右端が次の入庫）、赤い点 = 在庫が切れる日。
 */
export function StockTrend({
  name,
  asOf,
  nextDelivery,
  stock,
  reorderPoint,
  history,
  forecast,
}: {
  name: string;
  asOf: string;
  nextDelivery: string;
  stock: number;
  reorderPoint: number;
  history: number[];
  forecast: number[];
}) {
  const points = new Map<number, Point>();
  history.forEach((value, i) => points.set(i - (history.length - 1), { x: i - (history.length - 1), actual: value }));
  let left = stock;
  const projected: Point[] = [{ x: 0, projected: stock }];
  forecast.forEach((units, i) => {
    left = Math.max(0, left - units);
    projected.push({ x: i + 1, projected: left });
  });
  for (const point of projected) points.set(point.x, { ...points.get(point.x), ...point });

  const delivery = forecast.length + 1;
  const first = history.length > 0 ? -(history.length - 1) : 0;
  const data = [...points.values()].sort((a, b) => a.x - b.x);
  const top = Math.max(reorderPoint, stock, ...history, 1) * 1.15;
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast) : undefined;
  const label = `${name} の在庫の推移。今 ${stock} 個、発注点 ${reorderPoint.toFixed(1)}、${dayLabel(nextDelivery)} に入庫`;

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={CONFIG} className="aspect-auto h-14 w-[180px] justify-start">
        <LineChart data={data} accessibilityLayer={false} margin={{ top: 6, right: 6, bottom: 2, left: 6 }}>
          <XAxis type="number" dataKey="x" domain={[first, delivery]} hide />
          <YAxis domain={[0, top]} hide />
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <ReferenceArea x1={first} x2={delivery} y1={0} y2={reorderPoint} fill="var(--destructive)" fillOpacity={0.13} stroke="none" ifOverflow="hidden" />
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
              const point = payload?.[0]?.payload as Point | undefined;
              if (!active || !point) return null;
              const forecasted = point.x > 0;
              return (
                <div className="rounded-md border bg-popover px-2 py-1 text-[12px] text-popover-foreground shadow-md">
                  {dayLabel(addDays(asOf, point.x))} {forecasted ? "予測" : "在庫"} {Math.round((point.actual ?? point.projected ?? 0) * 10) / 10} 個
                </div>
              );
            }}
          />
        </LineChart>
      </ChartContainer>
    </div>
  );
}
