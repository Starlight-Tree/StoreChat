"use client";

import { Line, LineChart, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import { dayLabel } from "@/lib/format";
import { ChartContainer, ChartTooltip, type ChartConfig } from "./ui/chart";

type Point = { x: number; actual?: number; projected?: number };

const CONFIG: ChartConfig = {
  actual: { label: "在庫", color: "var(--chart-1)" },
  projected: { label: "予測", color: "var(--chart-1)" },
};

/** asOf（YYYY-MM-DD）の days 日後の日付（YYYY-MM-DD） */
function addDays(asOf: string, days: number): string {
  const date = new Date(`${asOf}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}

/**
 * 発注点の行の、在庫の推移（docs/adr/0053-reorder-point.md）。
 * 実線 = 直近の終わりの在庫、点線 = 次の入庫の前の日までの、予測で引いた在庫、破線 = 発注点、縦線 = 次の入庫の日。
 * 今の在庫の点が、破線より下にあるのが、発注点以下ということ。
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
  const label = `${name} の在庫の推移。今 ${stock} 個、発注点 ${reorderPoint.toFixed(1)}、${dayLabel(nextDelivery)} に入庫`;

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={CONFIG} className="aspect-auto h-14 w-[210px] justify-start">
        <LineChart data={data} accessibilityLayer={false} margin={{ top: 6, right: 6, bottom: 2, left: 6 }}>
          <XAxis type="number" dataKey="x" domain={[first, delivery]} hide />
          <YAxis domain={[0, top]} hide />
          <ReferenceLine x={delivery} stroke="var(--input)" strokeWidth={1} />
          <ReferenceLine y={reorderPoint} stroke="var(--muted-foreground)" strokeWidth={1.5} strokeDasharray="6 4" />
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="2 3" dot={false} isAnimationActive={false} connectNulls={false} />
          <ReferenceDot x={0} y={stock} r={4} fill="var(--color-actual)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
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
