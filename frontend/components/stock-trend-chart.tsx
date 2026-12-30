"use client";

import { useState } from "react";
import { Area, CartesianGrid, ComposedChart, Line, ReferenceArea, ReferenceDot, ReferenceLine, XAxis, YAxis } from "recharts";
import type { StockTrendDay, StockTrendOrderDay } from "@/lib/api";
import { dayLabel, formatAmount, pairedAxes } from "@/lib/format";
import { addDays, daysBetween, daysUntilStockout, forecastPoints, mergePoints, TREND_CONFIG, trendLabel, type TrendPoint } from "./stock-trend";
import { ink, TrendNames, type NamedPoint, type Spot } from "./stock-trend-names";
import { Term } from "./term";
import { ChartContainer, ChartTooltip } from "./ui/chart";

/** 縦軸の外側に、軸に沿わせて書く、軸の名前の列の幅（px） */
const AXIS_NAME = 18;
/** 左の縦軸の幅（px） */
const STOCK_AXIS = 40 + AXIS_NAME;
/** 右の縦軸（販売実績の累計）の幅（px） */
const SOLD_AXIS = 48 + AXIS_NAME;

/** グラフの中の数。10 以上は整数、それより小さい数は小数 1 桁 */
const short = (value: number) => (value < 10 ? value.toFixed(1) : String(Math.round(value)));
/** 発注の日の、足りない数。カードの「不足の目安」と同じ切り上げ。足りていれば 0 */
const missing = (order: StockTrendOrderDay) => Math.max(0, Math.ceil(order.reorder_point - order.stock_with_on_order));
export const average = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length;

/** 過去の発注の日も描くグラフの、1 日の動き。カーソルを当てたときに出す */
type DayDetail = { closing: number; received: number; afterReceipt: number; sold: number };
type AheadDetail = { closing: number; arriving?: number };
type DayPoint = TrendPoint & { soldTotal?: number; detail?: DayDetail; aheadDetail?: AheadDetail };

/**
 * 過去の発注の日も描くグラフの点。x の日付は、その日の朝。入荷は朝に届くので、入荷のある日は、入荷の前と後の 2 点を同じ x に置く
 * （線が、入荷の数だけ縦に上がる）。1 日の終わりの在庫は、次の日の朝の点になる（docs/adr/0091-past-order-points.md）。
 * ahead は、forecastPoints の点（1 日の終わりの在庫。最初の点は今日）
 */
export function morningPoints(asOf: string, history: StockTrendDay[], ahead: TrendPoint[], stock: number): DayPoint[] {
  const points: DayPoint[] = [];
  let soldTotal = 0;
  const [oldest] = history;
  let opening = oldest ? Math.max(0, oldest.stock + oldest.sold - oldest.received) : stock;
  for (const day of history) {
    const x = daysBetween(asOf, day.day);
    const afterReceipt = opening + day.received;
    const detail = { closing: day.stock, received: day.received, afterReceipt, sold: day.sold };
    points.push({ x, actual: opening, soldTotal, detail });
    if (day.received > 0) points.push({ x, actual: afterReceipt, soldTotal, detail });
    soldTotal += day.sold;
    opening = day.stock;
  }
  // 今日の終わり ＝ 明日の朝。ここから先は、予測で引いた在庫
  let left = stock;
  const detailOf = (point?: TrendPoint): AheadDetail | undefined => (point ? { closing: point.projected ?? 0, arriving: point.arriving } : undefined);
  points.push({ x: 1, actual: stock, soldTotal, projected: stock, aheadDetail: detailOf(ahead[1]) });
  ahead.slice(1).forEach((point, i) => {
    if (point.arriving) points.push({ x: point.x, projected: left + point.arriving, aheadDetail: detailOf(point) });
    left = point.projected ?? 0;
    points.push({ x: point.x + 1, projected: left, aheadDetail: detailOf(ahead[i + 2]) });
  });
  return points;
}

/** 縦軸の外側に、軸に沿わせて（下から上へ読む向きに回して）書く、軸の名前と単位 */
const axisName = (text: string, color: string, side: "left" | "right") => ({
  content: ({ viewBox }: { viewBox?: unknown }) => {
    const { x = 0, y = 0, width = 0, height = 0 } = (viewBox ?? {}) as { x?: number; y?: number; width?: number; height?: number };
    return (
      <text transform={`translate(${side === "left" ? x + 12 : x + width - 4} ${y + height / 2}) rotate(-90)`} textAnchor="middle" fontSize={12} fontWeight={600} fill={color}>
        {text}
      </text>
    );
  },
});

/**
 * 在庫の推移のページの大きなグラフ（docs/adr/0065-stock-trend.md）。印は行の小さなグラフ（stock-trend.tsx）と同じ。
 * 切りのよい軸の目盛りと、軸の名前と、次に発注できる入庫の縦の線を足す。カーソルを当てると、その日の入荷・在庫・予測・発注点が、名前と数の行で出る。
 * 過去の発注の日（orderDays）があれば、横軸の日付をその日の朝にして、在庫を線と面で（入荷の所で縦に上がる）、
 * 発注点（翌日に売れる見込み ＋ 安全在庫）と安全在庫を、発注の日の平均の水平線で描き、
 * 販売の 28 日の累計の線（右の目盛り）を重ねる。入荷で増えた分は、だいだい色の棒にして、数を書く。名前は線のそばに書く（stock-trend-names.tsx）。
 * 在庫が切れた日には点を置き、日ごとの発注点の線は描かない。カーソルでは、発注点の代わりに、その日の販売と、発注の日の「発注の数」（足りていたか）が出る（docs/adr/0091-past-order-points.md）。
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
  const [spots, setSpots] = useState<Spot[]>([]);
  const withOrders = orderDays.length > 0;
  const ahead = forecastPoints(stock, forecast, reorderPoints, arrivals);
  const past: TrendPoint[] = history.map((day) => ({ x: daysBetween(asOf, day.day), actual: day.stock, received: day.received || undefined }));
  const data: DayPoint[] = withOrders ? morningPoints(asOf, history, ahead, stock) : mergePoints(past, ahead);
  /** 1 日の終わりの在庫を描く所が、その日の何日後か */
  const closingAt = withOrders ? 1 : 0;
  const delivery = daysBetween(asOf, until);
  const first = past[0]?.x ?? 0;
  const orders = orderDays.map((order) => ({ ...order, x: daysBetween(asOf, order.day) }));
  const levels = withOrders ? { rop: average(orders.map((order) => order.reorder_line)), safety: average(orders.map((order) => order.safety_stock)) } : undefined;
  /** 水平線の、名前と、名前の説明 */
  const levelNames = levels
    ? [
        { name: "発注点", y: levels.rop, text: `発注点 ${short(levels.rop)}`, color: "var(--destructive)", help: "在庫がここまで減ったら、発注の合図です。線は、直近 28 日の平均です。" },
        { name: "安全在庫", y: levels.safety, text: `安全在庫 ${short(levels.safety)}`, color: "var(--muted-foreground)", help: "見込みより多く売れたときの備えです。線は、直近 28 日の平均です。" },
      ]
    : [];
  // 入荷した直後の在庫の所に、増えた分の棒を描く
  const receipts = withOrders ? data.flatMap((point) => (point.detail && point.detail.received > 0 && point.actual === point.detail.afterReceipt ? [{ x: point.x, y: point.actual, units: point.detail.received }] : [])) : [];
  const line = (value: (point: DayPoint) => number | undefined): NamedPoint[] => data.flatMap((point) => { const y = value(point); return y === undefined ? [] : [{ x: point.x, y }]; });
  const emptyDays = withOrders ? past.filter((point) => point.actual === 0 && point.x < 0) : [];
  const highest = Math.max(levels ? levels.rop : (reorderPoints[0] ?? 0), ...data.map((point) => Math.max(point.actual ?? 0, point.projected ?? 0)));
  const axes = pairedAxes(highest, withOrders ? Math.max(...data.map((point) => point.soldTotal ?? 0)) : highest);
  const top = axes.left.at(-1) ?? highest;
  const stockout = stock > 0 ? daysUntilStockout(stock, forecast, arrivals) : undefined;
  // 目盛りは、今日から 7 日ずつ前と、次に発注できる入庫の日
  const ticks = [-21, -14, -7, 0].filter((x) => x >= first).concat(delivery);
  const ropToday = forecast.length > 0 ? reorderPoints[0] : undefined;
  const point = levels ? `発注点 ${short(levels.rop)}` : ropToday === undefined ? undefined : `発注点 ${ropToday.toFixed(1)}`;
  const label = trendLabel(name, stock, onOrder, point, until);

  return (
    <div className="relative">
      <div role="img" aria-label={label}>
        <ChartContainer config={TREND_CONFIG} className={`aspect-auto w-full ${withOrders ? "h-[382px]" : "h-[320px]"}`}>
          <ComposedChart data={data} accessibilityLayer={false} margin={{ top: withOrders ? 24 : 8, right: withOrders ? 0 : 16, bottom: 4, left: 0 }}>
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
              ticks={axes.left}
              interval={0}
              tickFormatter={formatAmount}
              label={axisName("在庫（個）", ink("actual"), "left")}
              tickLine={false}
              axisLine={false}
              width={STOCK_AXIS}
            />
            {withOrders && (
              <YAxis className="sold-axis" yAxisId="sold" orientation="right" domain={[0, axes.right.at(-1) ?? "auto"]} ticks={axes.right} interval={0} tickFormatter={formatAmount} tickLine={false} axisLine={false} width={SOLD_AXIS}
                label={axisName("販売実績（累計・個）", ink("sold"), "right")}
              />
            )}
            <ReferenceArea x1={closingAt} x2={delivery} y1={0} y2={top} fill="var(--muted)" fillOpacity={1} stroke="none" ifOverflow="hidden" />
            <ReferenceLine
              x={delivery}
              stroke="var(--muted-foreground)"
              strokeDasharray="4 3"
              // 販売の線があるときは、線と右の目盛りに重ならないように、グラフの上に、縦の線で右をそろえて書く
              label={{ value: `${dayLabel(until)} 入庫`, ...(withOrders ? { position: "top", dx: -28 } : { position: "insideTopRight" }), offset: 6, fill: "var(--muted-foreground)", fontSize: 12 }}
            />
            {withOrders && <Area dataKey="actual" type="linear" stroke="none" fill="var(--color-actual)" fillOpacity={0.14} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />}
            <Line className="stock-line" dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} connectNulls={false} />
            {receipts.map((point) => (
              <ReferenceLine key={`received-${point.x}`} className="received-bar" segment={[{ x: point.x, y: point.y - point.units }, { x: point.x, y: point.y }]} stroke="var(--color-received)" strokeWidth={3} />
            ))}
            {levels && <ReferenceLine className="safety-line" y={levels.safety} stroke="var(--color-safety)" strokeWidth={1.5} strokeDasharray="6 4" />}
            {levels && <ReferenceLine className="rop-line" y={levels.rop} stroke="var(--color-rop)" strokeWidth={2} />}
            {ropToday !== undefined && !withOrders && (
              <Area dataKey="rop" type="linear" stroke="var(--color-rop)" strokeWidth={2} fill="var(--color-rop)" fillOpacity={0.13} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />
            )}
            {withOrders && <Line className="sold-line" yAxisId="sold" dataKey="soldTotal" stroke="var(--color-sold)" strokeWidth={2} dot={false} activeDot={false} isAnimationActive={false} connectNulls={false} />}
            <Line dataKey="projected" stroke="var(--color-projected)" strokeWidth={2} strokeDasharray="4 4" dot={false} isAnimationActive={false} connectNulls={false} />
            {emptyDays.map((point) => (
              <ReferenceDot key={`empty-${point.x}`} className="past-stockout" x={point.x + closingAt} y={0} r={4.5} fill="var(--destructive)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
            ))}
            <ReferenceDot x={closingAt} y={stock} r={5} fill="var(--color-actual)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
            {stockout !== undefined && (
              <ReferenceDot x={stockout + closingAt} y={0} r={5} fill="var(--destructive)" stroke="var(--background)" strokeWidth={2} ifOverflow="visible" />
            )}
            {withOrders && (
              <TrendNames
                stock={line((point) => point.actual)}
                sold={line((point) => point.soldTotal)}
                projected={line((point) => point.projected)}
                receipts={receipts}
                levels={levelNames}
                delivery={delivery}
                top={top}
                stockout={stockout === undefined ? undefined : { x: stockout + closingAt, text: `${dayLabel(addDays(asOf, stockout))} 切れ` }}
                onLevels={setSpots}
              />
            )}
            <ChartTooltip
              isAnimationActive={false}
              cursor={{ stroke: "var(--input)" }}
              content={({ active, payload }) => {
                const point = payload?.[0]?.payload as DayPoint | undefined;
                if (!active || !point) return null;
                const { detail, aheadDetail } = point;
                if (withOrders && !detail && !aheadDetail) return null; // 右端の、次に発注できる入庫の日
                const order = point.x < 0 ? orders.find((day) => day.x === point.x) : undefined;
                const projected = withOrders ? aheadDetail?.closing : point.x > 0 ? point.projected : undefined;
                const arriving = withOrders ? aheadDetail?.arriving : point.arriving;
                const received = detail?.received ?? point.received;
                const closing = withOrders ? detail?.closing : point.actual;
                const rows: { name: string; value: string; alert?: boolean }[] = [];
                if (received) rows.push({ name: "入荷", value: `+${received} 個` });
                if (detail) rows.push({ name: "販売", value: `${detail.sold} 個` });
                if (closing !== undefined) rows.push({ name: withOrders ? "終わりの在庫" : "在庫", value: `${closing} 個` });
                if (arriving !== undefined) rows.push({ name: "入荷の予定", value: `+${arriving} 個` });
                if (projected !== undefined) rows.push({ name: "在庫の予測", value: `${Math.round(projected * 10) / 10} 個` });
                if (order) rows.push({ name: "発注の数", ...(missing(order) > 0 ? { value: `${missing(order)} 個不足`, alert: true } : { value: "足りている" }) });
                if (!withOrders && point.rop !== undefined) rows.push({ name: "発注点", value: `${point.rop.toFixed(1)} 個` });
                return (
                  <div className="rounded-md border bg-popover px-3 py-2 text-[12px] text-popover-foreground shadow-md">
                    <p className="mb-1 font-semibold">{dayLabel(addDays(asOf, point.x))}{point.x === 0 ? "（今日）" : order ? "（発注の日）" : ""}</p>
                    <dl className="grid grid-cols-[auto_auto] gap-x-5 gap-y-0.5">
                      {rows.map(({ name: label, value, alert }) => (
                        <div key={label} className="contents">
                          <dt className="text-muted-foreground">{label}</dt>
                          <dd className={`text-right font-semibold tabular-nums ${alert ? "text-destructive" : ""}`}>{value}</dd>
                        </div>
                      ))}
                    </dl>
                  </div>
                );
              }}
            />
          </ComposedChart>
        </ChartContainer>
      </div>
      {/* 線の名前の説明。role="img" の中には押せる物を置けないので、名前の上に重ねる */}
      {levelNames.map((level, i) => {
        const spot = spots[i];
        return spot && <Term key={level.name} label={`${level.name}の説明`} help={level.help} className="absolute" style={{ ...spot, color: level.color }} />;
      })}
    </div>
  );
}
