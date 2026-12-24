"use client";

import { Area, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 軸の目盛りと、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の在庫（入庫があれば、その数）・予測（届く数があれば、その数）・発注点が出る。
 */
export function StockTrendChart({
  name,
  asOf,
  until,
  stock,
  onOrder,
  history,
  forecast,
  arrivals,
  reorderPoints,
}: {
  name: string;
  asOf: string;
  /** 次に発注できる入庫の日（docs/adr/0066-order-lead-time.md） */
  until: string;
  stock: number;
  onOrder: number;
  history: StockTrendDay[];
  forecast: number[];
  arrivals: number[];
  reorderPoints: number[];
}) {
  const past: TrendPoint[] = history.map((day) => ({ x: daysBetween(asOf, day.day), actual: day.stock, received: day.received }));
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals);
  const data = mergePoints(past, ahead);
  const delivery = daysBetween(asOf, until);
  const first = past[0]?.x ?? 0;
  const top = Math.ceil(Math.max(reorderPoints[0] ?? 0, stock, ...history.map((day) => day.stock), ...ahead.map((point) => point.projected ?? 0), 1) * 1.1);
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const label = trendLabel(name, stock, onOrder, ropToday, until);

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={TREND_CONFIG} className="aspect-auto h-[320px] w-full">
        <ComposedChart data={data} accessibilityLayer={false} margin={{ top: 22, right: 16, bottom: 4, left: 0 }}>
          <CartesianGrid vertical={false} strokeDasharray="3 3" />
          <XAxis
            type="number"
            dataKey="x"
            domain={[first, delivery]}
            ticks={ticks}
            tickFormatter={(x: number) => (x === 0 ? `${dayLabel(asOf)}（今日）` : dayLabel(addDays(asOf, x)))}
            tickLine={false}
            axisLine={false}
            tickMargin={8}
          />
          <YAxis domain={[0, top]} allowDecimals={false} tickLine={false} axisLine={false} width={40} />
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <ReferenceLine
            x={delivery}
            stroke="var(--muted-foreground)"
            strokeDasharray="4 3"
            label={{ value: `${dayLabel(until)} 入庫`, position: "insideTopRight", offset: 6, fill: "var(--muted-foreground)", fontSize: 12 }}
          />
          {ropToday !== undefined && (
            <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={2} fill="var(--color-rop)" fillOpacity={0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          )}
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="4 4" dot={false} isAnimationActive={false} connectNulls={false} />
          <ReferenceDot x={0} y={stock} r={5} fill="var(--color-actual)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
          {stockout !== undefined && (
            <ReferenceDot x={stockout} y={0} r={5} fill="var(--destructive)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
          )}
          <ChartTooltip
            isAnimationActive={false}
            cursor={{ stroke: "var(--input)" }}
            content={({ active, payload }) => {
              const point = payload?.[0]?.payload as TrendPoint | undefined;
              if (!active || !point) return null;
              return (
                <div className="grid gap-0.5 rounded-md border bg-popover px-2.5 py-1.5 text-[12.5px] text-popover-foreground shadow-md">
                  <span className="font-semibold">{dayLabel(addDays(asOf, point.x))}{point.x === 0 ? "（今日）" : ""}</span>
                  {point.actual !== undefined && (
                    <span>
                      在庫 {point.actual} 個{point.received ? <span className="text-muted-foreground">（入庫 +{point.received}）</span> : null}
                    </span>
                  )}
                  {point.x > 0 && point.projected !== undefined && (
                    <span>
                      予測で引いた在庫 {Math.round(point.projected * 10) / 10} 個
                      {point.arriving !== undefined && <span className="text-muted-foreground">（届く +{point.arriving}）</span>}
                    </span>
                  )}
                  {point.rop !== undefined && <span className="text-destructive">発注点 {point.rop.toFixed(1)} 個</span>}
                </div>
              );
            }}
          />
        </ComposedChart>
      </ChartContainer>
    </div>
  );
}
