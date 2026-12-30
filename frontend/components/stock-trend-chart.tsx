"use client";

import { Area, Bar, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay, StockTrendOrderDay } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/** 縦軸の幅（px）。過去の発注の日があるときは、線の名前「安全在庫（平均）30」が入る幅にする */
const AXIS = { plain: 40, named: 136 };
/** 右の縦軸（販売の累計）の幅（px） */
const SOLD_AXIS = 44;

/** グラフの中の数。10 以上は整数、それより小さい数は小数 1 桁 */
const short = (value: number) => (value < 10 ? value.toFixed(1) : String(Math.round(value)));
/** 発注の日の、足りない数。カードの「不足の目安」と同じ切り上げ。足りていれば 0 */
const missing = (order: StockTrendOrderDay) => Math.max(0, Math.ceil(order.reorder_point - order.stock_with_on_order));
const average = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length;

/** 縦軸の所に書く、線の名前と平均の数 */
function LineName({ cx = 0, cy = 0, text, color }: { cx?: number; cy?: number; text: string; color: string }) {
  return <text x={cx - 10} y={cy + 4} textAnchor="end" fontSize={12} fontWeight={600} fill={color}>{text}</text>;
}

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 軸の目盛りと、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の在庫（入庫があれば、その数）・予測（届く数があれば、その数）・発注点が出る。
 * 過去の発注の日（orderDays）があれば、在庫を面で、発注点（翌日に売れる見込み ＋ 安全在庫）と安全在庫を、発注の日の平均の水平線で描き、
 * 入荷の棒（左の目盛り）と、販売の 28 日の累計の線（右の目盛り）を重ねる。
 * 在庫が切れた日には点を置き、日ごとの発注点の線は描かない（docs/adr/0091-past-order-points.md）。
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
  /** グラフに描く、過去の発注の日（古い順） */
  orderDays?: StockTrendOrderDay[];
}) {
  let soldTotal = 0;
  const past: TrendPoint[] = history.map((day) => {
    soldTotal += day.sold;
    return { x: daysBetween(asOf, day.day), actual: day.stock, received: day.received || undefined, sold: day.sold, soldTotal };
  });
  const withOrders = orderDays.length > 0;
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals);
  const data = mergePoints(past, ahead);
  const delivery = daysBetween(asOf, until);
  const first = past[0]?.x ?? 0;
  const orders = orderDays.map((order) => ({ ...order, x: daysBetween(asOf, order.day) }));
  const levels = withOrders ? { rop: average(orders.map((order) => order.reorder_line)), safety: average(orders.map((order) => order.safety_stock)) } : undefined;
  const emptyDays = withOrders ? past.filter((point) => point.actual === 0 && point.x < 0) : [];
  const top = Math.ceil(
    Math.max(
      levels ? levels.rop : (reorderPoints[0] ?? 0), stock, ...history.map((day) => Math.max(day.stock, withOrders ? day.received : 0)), ...ahead.map((point) => point.projected ?? 0), 1,
    ) * 1.1,
  );
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const point = levels ? `発注点（平均）${short(levels.rop)}` : ropToday === undefined ? undefined : `発注点 ${ropToday.toFixed(1)}`;
  const label = trendLabel(name, stock, onOrder, point, until);
  // 線の名前を書く高さ。2 本の線が文字 1 行分より近いときは、上下に離す
  const row = top * 0.055;
  const names = levels && (() => {
    if (levels.rop - levels.safety >= row) return levels;
    const safety = Math.max(0, (levels.rop + levels.safety - row) / 2);
    return { rop: safety + row, safety };
  })();

  return (
    <div role="img" aria-label={label}>
      <ChartContainer config={TREND_CONFIG} className={`aspect-auto w-full ${withOrders ? "h-[360px]" : "h-[320px]"}`}>
        <ComposedChart data={data} accessibilityLayer={false} margin={{ top: 22, right: withOrders ? 0 : 16, bottom: 4, left: 0 }}>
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
          <YAxis
            domain={[0, top]}
            allowDecimals={false}
            tickFormatter={(value: number) => (names && [names.rop, names.safety].some((at) => Math.abs(value - at) < row) ? "" : String(value))} // 線の名前と重なる目盛りは、数を出さない
            tickLine={false}
            axisLine={false}
            width={withOrders ? AXIS.named : AXIS.plain}
          />
          {withOrders && (
            <YAxis className="sold-axis" yAxisId="sold" orientation="right" domain={[0, "auto"]} allowDecimals={false} tickLine={false} axisLine={false} width={SOLD_AXIS} />
          )}
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <ReferenceLine
            x={delivery}
            stroke="var(--muted-foreground)"
            strokeDasharray="4 3"
            label={{ value: `${dayLabel(until)} 入庫`, position: "insideTopRight", offset: 6, fill: "var(--muted-foreground)", fontSize: 12 }}
          />
          {withOrders && <Area dataKey="actual" type="linear" stroke="none" fill="var(--color-actual)" fillOpacity={0.14} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />}
          {withOrders && <Bar className="received-bar" dataKey="received" fill="var(--color-received)" barSize={8} radius={[2, 2, 0, 0]} isAnimationActive={false} />}
          {levels && <ReferenceLine className="safety-line" y={levels.safety} stroke="var(--color-safety)" strokeWidth={1.5} strokeDasharray="6 4" />}
          {levels && <ReferenceLine className="rop-line" y={levels.rop} stroke="var(--color-rop)" strokeWidth={2} />}
          {levels && names && (
            <ReferenceDot x={first} y={names.safety} ifOverflow="visible" shape={({ cx, cy }) => <LineName cx={cx} cy={cy} text={`安全在庫（平均）${short(levels.safety)}`} color="var(--color-safety)" />} />
          )}
          {levels && names && (
            <ReferenceDot x={first} y={names.rop} ifOverflow="visible" shape={({ cx, cy }) => <LineName cx={cx} cy={cy} text={`発注点（平均）${short(levels.rop)}`} color="var(--color-rop)" />} />
          )}
          {ropToday !== undefined && !withOrders && (
            <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={2} fill="var(--color-rop)" fillOpacity={0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          )}
          {withOrders && <Line className="sold-line" yAxisId="sold" dataKey="soldTotal" stroke="var(--color-sold)" strokeWidth={2} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />}
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="4 4" dot={false} isAnimationActive={false} connectNulls={false} />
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
              const order = point.x < 0 ? orders.find((day) => day.x === point.x) : undefined;
              return (
                <div className="grid gap-0.5 rounded-md border bg-popover px-2.5 py-1.5 text-[12px] text-popover-foreground shadow-md">
                  <span className="font-semibold">{dayLabel(addDays(asOf, point.x))}{point.x === 0 ? "（今日）" : order ? "（発注の日）" : ""}</span>
                  {point.actual !== undefined && (
                    <span>
                      在庫 {point.actual} 個{point.received && !withOrders ? <span className="text-muted-foreground">（入庫 +{point.received}）</span> : null}
                    </span>
                  )}
                  {withOrders && point.received !== undefined && <span>入荷 {point.received} 個</span>}
                  {withOrders && point.sold !== undefined && (
                    <span>
                      販売 {point.sold} 個<span className="text-muted-foreground">（累計 {point.soldTotal} 個）</span>
                    </span>
                  )}
                  {point.x > 0 && point.projected !== undefined && (
                    <span>
                      予測で引いた在庫 {Math.round(point.projected * 10) / 10} 個
                      {point.arriving !== undefined && <span className="text-muted-foreground">（届く +{point.arriving}）</span>}
                    </span>
                  )}
                  {order && (
                    <span className="text-destructive">
                      発注点 {order.reorder_line.toFixed(1)} 個
                      <span className="text-muted-foreground">（うち安全在庫 {order.safety_stock.toFixed(1)}）</span>
                    </span>
                  )}
                  {order && <span>在庫 ＋ 発注済み {order.stock_with_on_order} 個</span>}
                  {order && (
                    <span>
                      その次の入庫までに要る数 {order.reorder_point.toFixed(1)} 個（{missing(order) > 0 ? `${missing(order)} 個足りない` : "足りている"}）
                    </span>
                  )}
                  {point.rop !== undefined && !withOrders && <span className="text-destructive">発注点 {point.rop.toFixed(1)} 個</span>}
                  {point.rop !== undefined && withOrders && point.x === 0 && <span>次の入庫までに要る数 {point.rop.toFixed(1)} 個</span>}
                </div>
              );
            }}
          />
        </ComposedChart>
      </ChartContainer>
    </div>
  );
}
