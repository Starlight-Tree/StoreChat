import type { Comparison, SalesDimension, SalesRow } from "@/lib/api";

export const dimensionName: Record<SalesDimension, string> = {
  month: "月",
  store: "店舗",
  hour: "時間帯",
  region: "地域",
  category: "カテゴリ",
  product: "商品",
};

export const comparisonName: Record<Comparison, string> = { previous_month: "前月比", previous_year: "前年同月比" };

/** 比べる相手の売上の呼び方 */
export const comparedName: Record<Comparison, string> = { previous_month: "前の月", previous_year: "前の年の同じ月" };

const numbers = new Intl.NumberFormat("ja-JP");

export const formatAmount = (value: number) => numbers.format(value);

/** 比（1.05 → "105.0%"）。値がなければ "—" */
export const formatPercent = (value?: number) => (value === undefined ? "—" : `${(value * 100).toFixed(1)}%`);

/** 小数。値がなければ "—" */
export const formatDecimal = (value?: number, digits = 2) => (value === undefined ? "—" : value.toFixed(digits));

const clock = new Intl.DateTimeFormat("ja-JP", {
  timeZone: "Asia/Tokyo",
  month: "numeric",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
  hourCycle: "h23",
});

/** 質問した日時（"2026-12-12T03:27:00Z" など）→ 日本時間の "12/12 12:27" */
export function askedAt(iso: string): string {
  const part = Object.fromEntries(clock.formatToParts(new Date(iso)).map(({ type, value }) => [type, value]));
  return `${part.month}/${part.day} ${Number(part.hour)}:${part.minute}`;
}

/** "2026-11-03" → "11/3" */
export function dayLabel(date: string): string {
  const [, month, day] = date.split("-");
  return `${Number(month)}/${Number(day)}`;
}

/** "2026-09" → "2026年9月" */
export function monthLabel(month: string): string {
  const [year, number] = month.split("-");
  return `${year}年${Number(number)}月`;
}

export function cellText(row: SalesRow, dimension: SalesDimension): string {
  switch (dimension) {
    case "month":
      return monthLabel(row.month ?? "");
    case "store":
      return row.store_name ?? "";
    case "hour":
      return `${row.hour}時`;
    case "region":
      return row.region_name ?? "";
    case "category":
      return row.category_name ?? "";
    case "product":
      return row.product_name ?? "";
  }
}

type Axis = { max: number; unit: number; unitName: string; ticks: number[] };

/** 縦軸の目盛り。切りのよい値で、4 つ前後に区切る。 */
export function axisFor(largest: number): Axis {
  const [unit, unitName] = largest >= 1_000_000 ? [1_000_000, "百万円"] : largest >= 10_000 ? [10_000, "万円"] : [1, "円"];
  const rough = Math.max(largest, 1) / unit / 4;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = ([1, 2, 2.5, 5, 10].find((n) => n * power >= rough) ?? 10) * power * unit;
  const count = Math.max(Math.ceil(largest / step), 1);
  return { max: step * count, unit, unitName, ticks: Array.from({ length: count + 1 }, (_, i) => i * step) };
}
