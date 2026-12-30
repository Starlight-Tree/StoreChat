"use client";

import { Area, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay, StockTrendOrderDay } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/** グラフの中に書く名前と数。線と重なっても読めるように、地の色でふちどる */
const LABEL = { fontSize: 12, fontWeight: 600, stroke: "var(--background)", strokeWidth: 4, paintOrder: "stroke" } as const;
/** 発注点の横線の、中心から片側の長さ（px） */
const HALF = 15;

/** グラフの中の数。10 以上は整数、それより小さい数は小数 1 桁（正しい値は、カーソルを当てると出る） */
const short = (value: number) => (value < 10 ? value.toFixed(1) : String(Math.round(value)));

/** 発注点の印。短い横線と、その上・下・右のどこかに書く数。named は、頭に名前が付く 1 つ目（横線の左端にそろえる） */
function OrderMark({ cx = 0, cy = 0, value, place, named }: { cx?: number; cy?: number; value: string; place: "above" | "below" | "right"; named: boolean }) {
  const right = place === "right";
  return (
    <g className="order-mark">
      <line x1={cx - HALF} x2={cx + HALF} y1={cy} y2={cy} stroke="var(--color-rop)" strokeWidth={3} strokeLinecap="round" />
      <text
        x={right ? cx + HALF + 7 : named ? cx - HALF : cx} y={cy + { above: -9, below: 17, right: 4 }[place]}
        textAnchor={right || named ? "start" : "middle"} fill="var(--color-rop)" {...LABEL}
      >
        {value}
      </text>
    </g>
  );
}

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 軸の目盛りと、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の在庫（入庫があれば、その数）・予測（届く数があれば、その数）・発注点が出る。
 * 過去の発注の日（orderDays）があれば、発注の日の発注点を短い横線と数で、在庫 ＋ 発注済みを丸で、足りない分を点線で描く。安全在庫は、
 * その平均の 1 本の線。在庫が切れた日には点を置き、日ごとの発注点の線は描かない（docs/adr/0091-past-order-points.md）。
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
  const safety = withOrders ? orders.reduce((sum, order) => sum + order.safety_stock, 0) / orders.length : undefined;
  const emptyDays = withOrders ? past.filter((point) => point.actual === 0 && point.x < 0) : [];
  const top = Math.ceil(
    Math.max(
      reorderPoints[0] ?? 0, stock, ...history.map((day) => day.stock), ...ahead.map((point) => point.projected ?? 0),
      ...orders.flatMap((order) => [order.reorder_point, order.stock_with_on_order]), 1,
    ) * 1.1,
  );
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const label = trendLabel(name, stock, onOrder, ropToday, until);
  const close = (a: number, b: number) => Math.abs(a - b) < top * 0.05; // 文字 1 行分（約 15px）より近い
  // 発注点の横線。今日の分は、日ごとの発注点の今日の値を使う（今日が発注の日でなくても描く）
  const marks = orders.filter((order) => order.x < 0).map((order) => ({ x: order.x, level: order.reorder_point, held: order.stock_with_on_order }));
  if (withOrders && ropToday !== undefined) marks.push({ x: 0, level: ropToday, held: stock + onOrder });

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
          <YAxis
            domain={[0, top]}
            allowDecimals={false}
            tickFormatter={(value: number) => (safety !== undefined && close(value, safety) ? "" : String(value))} // 「安全在庫 n」と重なる目盛りは、数を出さない
            tickLine={false}
            axisLine={false}
            width={withOrders ? 96 : 40}
          />
          <ReferenceArea x1={0} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
          <ReferenceLine
            x={delivery}
            stroke="var(--muted-foreground)"
            strokeDasharray="4 3"
            label={{ value: `${dayLabel(until)} 入庫`, position: "insideTopRight", offset: 6, fill: "var(--muted-foreground)", fontSize: 12 }}
          />
          {safety !== undefined && <ReferenceArea y1={0} y2={safety} fill="var(--color-safety)" fillOpacity={0.1} stroke="none" />}
          {safety !== undefined && (
            <ReferenceLine
              className="safety-line" y={safety} stroke="var(--color-safety)" strokeWidth={1.5} strokeDasharray="6 4"
              label={{ value: `安全在庫 ${short(safety)}`, position: "left", offset: 10, fill: "var(--color-safety)", fontSize: 12, fontWeight: 600 }}
            />
          )}
          {ropToday !== undefined && !withOrders && (
            <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={2} fill="var(--color-rop)" fillOpacity={0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
          )}
          <Line dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
          <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="4 4" dot={false} isAnimationActive={false} connectNulls={false} />
          {marks.filter((mark) => mark.held < mark.level).map((mark) => (
            <ReferenceLine
              key={`short-${mark.x}`} className="order-short" stroke="var(--color-rop)" strokeOpacity={0.7} strokeDasharray="2 3"
              segment={[{ x: mark.x, y: mark.level }, { x: mark.x, y: mark.held }]}
            />
          ))}
          {marks.map((mark, i) => (
            <ReferenceDot
              key={`mark-${mark.x}`} x={mark.x} y={mark.level} ifOverflow="visible"
              shape={({ cx, cy }) => (
                <OrderMark
                  cx={cx} cy={cy} named={i === 0}
                  value={`${i === 0 ? "発注点 " : mark.x === 0 ? "今日 " : ""}${short(mark.level)}`}
                  // 数は、丸と反対の側に書く。今日の分は、右に 3 日分の幅があれば、横線の右に書く
                  place={mark.x === 0 && i > 0 && delivery >= 3 ? "right" : mark.held > mark.level ? "below" : "above"}
                />
              )}
            />
          ))}
          {orders.map((order, i) => (
            <ReferenceDot
              key={`dot-${order.day}`} className="order-dot" x={order.x} y={order.stock_with_on_order} r={4.5} fill="var(--background)" stroke="var(--color-actual)" strokeWidth={2} ifOverflow="visible"
              label={i > 0 ? undefined : ({ viewBox }) => {
                const { x = 0, y = 0, width = 0, height = 0 } = viewBox as { x?: number; y?: number; width?: number; height?: number };
                const next = orders[1]?.stock_with_on_order;
                // 名前は、最初の丸の右に書く。横線か次の丸に当たるときは、横線と反対の側に書く
                const held = order.stock_with_on_order;
                const beside = !close(held, order.reorder_point) && (next === undefined || !close(held, next));
                const [cx, cy] = [x + width / 2, y + height / 2];
                const [dx, dy] = beside ? [12, 4] : held > order.reorder_point ? [-5, -11] : [-5, 20];
                return <text x={cx + dx} y={cy + dy} fill="var(--color-actual)" {...LABEL}>在庫 ＋ 発注済み</text>;
              }}
            />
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
    </div>
  );
}
