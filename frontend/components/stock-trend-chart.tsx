"use client";

import { Area, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay, StockTrendOrderDay } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/** 縦軸の幅（px）。過去の発注の日があるときは、線の名前「安全在庫（平均）30」が入る幅にする */
const AXIS = { plain: 40, named: 136 };
/** グラフの右の余白（px） */
const RIGHT = 16;

/** グラフの中の数。10 以上は整数、それより小さい数は小数 1 桁 */
const short = (value: number) => (value < 10 ? value.toFixed(1) : String(Math.round(value)));
const average = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length;

/** 縦軸の所に書く、線の名前と平均の数 */
function LineName({ cx = 0, cy = 0, text, color }: { cx?: number; cy?: number; text: string; color: string }) {
  return <text x={cx - 10} y={cy + 4} textAnchor="end" fontSize={12} fontWeight={600} fill={color}>{text}</text>;
}

/**
 * グラフの下の段。発注の日ごとに、在庫 ＋ 発注済みが発注点に足りなかった数を、棒と数で出す。足りていた回は 0。
 * 横の位置は、上のグラフの横軸とそろえる。数は、カードの「不足の目安」と同じ切り上げ。
 */
function OrderShortages({ orders, first, last }: { orders: { x: number; units: number }[]; first: number; last: number }) {
  const most = Math.max(...orders.map((order) => order.units));
  return (
    <div className={`relative mt-1 text-[12px] font-semibold ${most > 0 ? "h-14" : "h-7"}`}>
      <span className="absolute bottom-1 left-0 text-right text-muted-foreground" style={{ width: AXIS.named - 10 }}>発注の日の不足</span>
      <div className="absolute inset-y-0 border-b border-border" style={{ left: AXIS.named, right: RIGHT }}>
        {orders.map(({ x, units }) => (
          <div
            key={x} className={`order-short absolute bottom-0 flex -translate-x-1/2 flex-col items-center leading-[1.3] ${units > 0 ? "text-destructive" : "text-muted-foreground"}`}
            style={{ left: `${((x - first) / (last - first)) * 100}%` }}
          >
            {units}
            {units > 0 && <span className="w-3.5 rounded-t-[2px] bg-destructive" style={{ height: Math.max(2, (units / most) * 34) }} />}
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 軸の目盛りと、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の在庫（入庫があれば、その数）・予測（届く数があれば、その数）・発注点が出る。
 * 過去の発注の日（orderDays）があれば、在庫を面で、発注点と安全在庫を、発注の日の平均の水平線で描き、下の段に、発注の日ごとの不足を出す。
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
  const past: TrendPoint[] = history.map((day) => ({ x: daysBetween(asOf, day.day), actual: day.stock, received: day.received }));
  const withOrders = orderDays.length > 0;
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals);
  const data = mergePoints(past, ahead);
  const delivery = daysBetween(asOf, until);
  const first = past[0]?.x ?? 0;
  const orders = orderDays.map((order) => ({ ...order, x: daysBetween(asOf, order.day) }));
  const levels = withOrders ? { rop: average(orders.map((order) => order.reorder_point)), safety: average(orders.map((order) => order.safety_stock)) } : undefined;
  const emptyDays = withOrders ? past.filter((point) => point.actual === 0 && point.x < 0) : [];
  const top = Math.ceil(
    Math.max(
      levels ? levels.rop : (reorderPoints[0] ?? 0), stock, ...history.map((day) => day.stock), ...ahead.map((point) => point.projected ?? 0), 1,
    ) * 1.1,
  );
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const label = trendLabel(name, stock, onOrder, ropToday, until);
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
        <ComposedChart data={data} accessibilityLayer={false} margin={{ top: 22, right: RIGHT, bottom: 4, left: 0 }}>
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
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <ReferenceLine
            x={delivery}
            stroke="var(--muted-foreground)"
            strokeDasharray="4 3"
            label={{ value: `${dayLabel(until)} 入庫`, position: "insideTopRight", offset: 6, fill: "var(--muted-foreground)", fontSize: 12 }}
          />
          {withOrders && <Area dataKey="actual" type="linear" stroke="none" fill="var(--color-actual)" fillOpacity={0.14} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />}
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
                  {order && <span>発注の日。在庫 ＋ 発注済み {order.stock_with_on_order} 個</span>}
                  {order && (
                    <span className="text-destructive">
                      発注点 {order.reorder_point.toFixed(1)} 個
                      <span className="text-muted-foreground">（うち安全在庫 {order.safety_stock.toFixed(1)}）</span>
                    </span>
                  )}
                  {point.rop !== undefined && (!withOrders || point.x === 0) && <span className="text-destructive">発注点 {point.rop.toFixed(1)} 個</span>}
                </div>
              );
            }}
          />
        </ComposedChart>
      </ChartContainer>
      {withOrders && (
        <OrderShortages
          orders={orders.map((order) => ({ x: order.x, units: Math.max(0, Math.ceil(order.reorder_point - order.stock_with_on_order)) }))}
          first={first} last={delivery}
        />
      )}
    </div>
  );
}
