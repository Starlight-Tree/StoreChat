"use client";

import { Area, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay, StockTrendOrderDay } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 軸の目盛りと、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の在庫（入庫があれば、その数）・予測（届く数があれば、その数）・発注点が出る。
 * 過去の発注の日（orderDays）があれば、発注の日の発注点を段で、安全在庫を帯で、在庫 ＋ 発注済みを丸で描き、在庫が切れた日に点を置く
 * （docs/adr/0091-past-order-points.md）。段は次の発注の日で終わり、そこに予測の回が無ければ、伸ばさない。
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
  orderDays = [],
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
  /** 過去の発注の日（古い順） */
  orderDays?: StockTrendOrderDay[];
}) {
  const past: TrendPoint[] = history.map((day) => ({ x: daysBetween(asOf, day.day), actual: day.stock, received: day.received }));
  const withOrders = orderDays.length > 0;
  // 今日から先の安全在庫 = その日の発注点 − その日から先の売れる見込み（過去の段の続き）
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals).map((point, i) => {
    if (!withOrders || point.rop === undefined) return point;
    const expected = forecast.slice(i).reduce((sum, units) => sum + units, 0);
    return { ...point, safety: Math.max(0, Math.round((point.rop - expected) * 10) / 10) };
  });
  const data = mergePoints(past, ahead);
  const delivery = daysBetween(asOf, until);
  const first = past[0]?.x ?? 0;
  // 段は、グラフの左端から今日までに収める。next は、次の発注の日にも値があるときの、その発注点（つなぎ目を描く）
  const levels = orderDays.map((order, i) => ({
    ...order,
    x: daysBetween(asOf, order.day),
    from: Math.max(daysBetween(asOf, order.day), first),
    to: Math.min(daysBetween(asOf, order.next_order_day), 0),
    next: orderDays[i + 1]?.day === order.next_order_day ? orderDays[i + 1]?.reorder_point : undefined,
  }));
  const spans = levels.filter((level) => level.from < level.to); // 今日が発注の日なら、段は無く、丸だけ
  const emptyDays = withOrders ? past.filter((point) => point.actual === 0 && point.x < 0) : [];
  const top = Math.ceil(
    Math.max(
      reorderPoints[0] ?? 0, stock, ...history.map((day) => day.stock), ...ahead.map((point) => point.projected ?? 0),
      ...levels.flatMap((level) => [level.reorder_point, level.stock_with_on_order]), 1,
    ) * 1.1,
  );
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const label = trendLabel(name, stock, onOrder, ropToday, until);

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={TREND_CONFIG} className={`aspect-auto w-full ${withOrders ? "h-[360px]" : "h-[320px]"}`}>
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
          {spans.map((level) => (
            <ReferenceArea key={`safety-${level.day}`} className="order-safety" x1={level.from} x2={level.to} y1={0} y2={level.safety_stock} fill="var(--color-safety)" fillOpacity={0.24} stroke="none" />
          ))}
          {spans.map((level) => (
            <ReferenceLine
              key={`safety-top-${level.day}`} className="order-safety-top" stroke="var(--color-safety)" strokeDasharray="4 3"
              segment={[{ x: level.from, y: level.safety_stock }, { x: level.to, y: level.safety_stock }]}
            />
          ))}
          {withOrders && (
            <Area dataKey="safety" type="linear" stroke="var(--color-safety)" strokeWidth={1} strokeDasharray="4 3" fill="var(--color-safety)" fillOpacity={0.24} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          )}
          {spans.map((level) => (
            <ReferenceLine
              key={`level-${level.day}`} className="order-level" stroke="var(--color-rop)" strokeWidth={1.5}
              segment={[{ x: level.from, y: level.reorder_point }, { x: level.to, y: level.reorder_point }]}
            />
          ))}
          {spans.filter((level) => level.next !== undefined).map((level) => (
            <ReferenceLine
              key={`step-${level.day}`} className="order-step" stroke="var(--color-rop)" strokeWidth={1.5}
              segment={[{ x: level.to, y: level.reorder_point }, { x: level.to, y: level.next }]}
            />
          ))}
          {ropToday !== undefined && (
            <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={2} fill="var(--color-rop)" fillOpacity={withOrders ? 0.1 : 0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          )}
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="4 4" dot={false} isAnimationActive={false} connectNulls={false} />
          {levels.filter((level) => level.x >= first).map((level) => (
            <ReferenceDot key={`dot-${level.day}`} className="order-dot" x={level.x} y={level.stock_with_on_order} r={4.5} fill="var(--background)" stroke="var(--color-actual)" strokeWidth={2} ifOverflow="visible" />
          ))}
          {emptyDays.map((point) => (
            <ReferenceDot key={`empty-${point.x}`} className="past-stockout" x={point.x} y={0} r={4.5} fill="var(--destructive)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
          ))}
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
              const order = point.x < 0 ? spans.find((level) => level.from <= point.x && point.x < level.to) : undefined;
              return (
                <div className="grid gap-0.5 rounded-md border bg-popover px-2.5 py-1.5 text-[12px] text-popover-foreground shadow-md">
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
                  {order?.x === point.x && <span>発注の日。在庫 ＋ 発注済み {order.stock_with_on_order} 個</span>}
                  {order && (
                    <span className="text-destructive">
                      {order.x === point.x ? "発注点" : `${dayLabel(order.day)} の発注点`} {order.reorder_point.toFixed(1)} 個
                      <span className="text-muted-foreground">（うち安全在庫 {order.safety_stock.toFixed(1)}）</span>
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
