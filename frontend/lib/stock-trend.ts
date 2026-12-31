// 在庫の推移の計算（docs/adr/0065-stock-trend.md）。日付の足し引き・切れる日・発注の日の絞り込みと、グラフの点。描画は、components の stock-trend.tsx と stock-trend-chart.tsx。
import type { StockTrendDay, StockTrendOrderDay, StockTrendResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";

/** グラフの 1 点。x は最後の日（今日）から何日後か（過去は負） */
export type TrendPoint = { x: number; actual?: number; projected?: number; rop?: number; received?: number; arriving?: number };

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

/** グラフの 28 日の中の、過去の発注の日（docs/adr/0091-past-order-points.md）。28 日の前の 1 回は、入らない */
export function recentOrders(trend: Pick<StockTrendResult, "as_of" | "order_days">) {
  const first = addDays(trend.as_of, -27);
  return (trend.order_days ?? []).filter((order) => order.day >= first);
}

/**
 * 現在庫に、届く数（arrivals。予測と同じ日の並びで、その日の朝に届く）を足しながら予測を引いていき、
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

/** グラフの名前。「<店舗>の<商品> の在庫の推移。今 n 個（・発注済み n 個）、発注点 n、<日> の入荷まで」。point は「発注点 n」（描かなければ省く） */
export function trendLabel(name: string, stock: number, onOrder: number, point: string | undefined, until: string): string {
  const now = `今 ${stock} 個${onOrder > 0 ? `・発注済み ${onOrder} 個` : ""}`;
  return `${name} の在庫の推移。${now}${point ? `、${point}` : ""}、${dayLabel(until)} の入荷まで`;
}

/** 在庫の推移のページの URL（docs/adr/0065-stock-trend.md） */
export function itemHref(storeId: number, productId: number): string {
  return `/reports/stock/${storeId}/${productId}`;
}

/**
 * 今日から次回発注の入荷の前の日までの点（x = 0〜予測の日数）。予測で引いた在庫（届く日は、発注済みの数を足す。0 より下には描かない）と、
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

/** 発注の日の、足りない数。カードの「不足数」と同じ切り上げ。足りていれば 0 */
export const missing = (order: StockTrendOrderDay) => Math.max(0, Math.ceil(order.reorder_point - order.stock_with_on_order));
export const average = (values: number[]) => values.reduce((sum, value) => sum + value, 0) / values.length;

/** 過去の発注の日も描くグラフの、1 日の動き。カーソルを当てたときに出す */
type DayDetail = { closing: number; received: number; afterReceipt: number; sold: number };
type AheadDetail = { closing: number; arriving?: number };
export type DayPoint = TrendPoint & { soldTotal?: number; detail?: DayDetail; aheadDetail?: AheadDetail };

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
