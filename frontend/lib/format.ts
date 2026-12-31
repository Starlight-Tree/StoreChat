import type { Comparison, HomeMetric, Period, SalesDimension, SalesRow } from "@/lib/api";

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
export const comparedName: Record<Comparison, string> = { previous_month: "前の月", previous_year: "前年の同じ月" };

/** 最初の画面で追う指標の名前 */
export const metricName: Record<HomeMetric, string> = {
  sales: "売上",
  customers: "客数",
  spend: "客単価",
  risk: "欠品リスク",
  stockout: "欠品率",
  repeat: "リピート率",
};

const numbers = new Intl.NumberFormat("ja-JP");

export const formatAmount = (value: number) => numbers.format(value);

/** 円を万円に丸める */
export const inMan = (yen: number) => formatAmount(Math.round(yen / 10000));

/** 比（1.05 → "105.0%"）。値がなければ "—" */
export const formatPercent = (value?: number, digits = 1) => (value === undefined ? "—" : `${(value * 100).toFixed(digits)}%`);

/** 前年比など、増減を見せる比（1.026 → "+2.6%"、0.98 → "-2.0%"）。値がなければ "—" */
export const formatGrowth = (ratio?: number) => {
  if (ratio === undefined) return "—";
  const change = (ratio - 1) * 100;
  // 表示の桁に丸めて 0 なら、増減なし（「-0.0%」を出さない）
  const digits = Math.abs(change).toFixed(1);
  if (digits === "0.0") return "±0.0%";
  return `${change > 0 ? "+" : "-"}${digits}%`;
};

/** 前年比などを、文の中の書き方にする（「3.9% 増」）。増減なしは「±0.0%」のまま */
export const growthInWords = (ratio?: number) => {
  const text = formatGrowth(ratio);
  return /^[+-]/.test(text) ? `${text.slice(1)} ${text.startsWith("+") ? "増" : "減"}` : text;
};

/** 整数に丸めて、桁を区切る（1303.7 → "1,304"）。値がなければ "—" */
export const formatRounded = (value?: number) => (value === undefined ? "—" : numbers.format(Math.round(value)));

/** "2026-11" → "2026 年 11 月" */
export const reportMonthLabel = (month: string) => {
  const [year, number] = month.split("-");
  return `${year} 年 ${Number(number)} 月`;
};

/** "2026-11" → "11 月" */
export const monthOnlyLabel = (month: string) => `${Number(month.split("-")[1])} 月`;

/** 月の 1 日からの期間が、月の途中で終わるときの、最後の日（12）。月のまるごとなら undefined（docs/adr/0088-month-to-date.md） */
export function partialDay({ to }: Period): number | undefined {
  const [year = 0, month = 0, last = 0] = to.split("-").map(Number);
  return last === new Date(Date.UTC(year, month, 0)).getUTCDate() ? undefined : last;
}

/** 月の名前に付ける日。まるごとの月は付けない。"" ・ " 1 日" ・ " 1〜12 日" */
function daysLabel(period: Period): string {
  const last = partialDay(period);
  return last === undefined ? "" : last === 1 ? " 1 日" : ` 1〜${last} 日`;
}

/** 集計した期間。"11 月"、月の途中までなら "12 月 1〜12 日" */
export const periodLabel = (period: Period) => monthOnlyLabel(period.to) + daysLabel(period);

/** 年の付いた、集計した期間。"2026 年 11 月"、月の途中までなら "2026 年 12 月 1〜12 日" */
export const fullPeriodLabel = (period: Period) => reportMonthLabel(period.to) + daysLabel(period);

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

const day = new Intl.DateTimeFormat("ja-JP", { timeZone: "Asia/Tokyo", year: "numeric", month: "numeric", day: "numeric" });

/**
 * 発言の時刻。「今日 21:02」「昨日 20:41」「11月14日 21:02」「2025年11月14日 21:02」（日本時間。MixSim と同じ書き方）。
 * 時刻がないか、読めなければ null。
 */
export function sentAtLabel(iso: string | undefined, now = new Date()): string | null {
  const at = new Date(iso ?? "");
  if (Number.isNaN(at.getTime())) return null;
  const part = (date: Date) => Object.fromEntries(clock.formatToParts(date).map(({ type, value }) => [type, value]));
  const time = `${Number(part(at).hour)}:${part(at).minute}`;
  if (day.format(at) === day.format(now)) return `今日 ${time}`;
  // 日本には夏時間がないので、24 時間前が前の日
  if (day.format(at) === day.format(new Date(now.getTime() - 24 * 60 * 60 * 1000))) return `昨日 ${time}`;
  const year = (date: Date) => day.formatToParts(date).find(({ type }) => type === "year")!.value;
  const date = `${part(at).month}月${part(at).day}日`;
  return year(at) === year(now) ? `${date} ${time}` : `${year(at)}年${date} ${time}`;
}

/** 日時 → 日本時間の "12 月 28 日"。今年でなければ、年も付ける */
export function dateLabel(iso: string, now = new Date()): string {
  const part = (date: Date) => Object.fromEntries(day.formatToParts(date).map(({ type, value }) => [type, value]));
  const at = part(new Date(iso));
  const date = `${at.month} 月 ${at.day} 日`;
  return at.year === part(now).year ? date : `${at.year} 年 ${date}`;
}

/** かかった時間。整数の秒（「2s」。1 秒未満も 1s）、1 分以上は「1m 5s」 */
export function elapsedLabel(ms: number): string {
  const whole = Math.max(1, Math.round(ms / 1000));
  return whole < 60 ? `${whole}s` : `${Math.floor(whole / 60)}m${whole % 60 ? ` ${whole % 60}s` : ""}`;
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

// 目盛りに使う単位。大きい数は、万・百万でまとめる
const axisUnit = (largest: number, base: string): [number, string] =>
  largest >= 1_000_000 ? [1_000_000, `百万${base}`] : largest >= 10_000 ? [10_000, `万${base}`] : [1, base];

/**
 * 折れ線の縦軸。0 からは始めず、値の幅に合わせて切りのよい目盛りにする（棒と違い、線は高さでなく動きを読む）。
 * 幅がごく小さいときは、いちばん大きい値の 1 割を幅の下限にする（わずかな差を、大きな上下に見せない）。
 */
export function lineAxisFor(values: number[], base = "円"): Axis & { min: number } {
  if (values.length === 0) return { min: 0, max: 1, unit: 1, unitName: base, ticks: [0, 1] };
  const largest = Math.max(...values);
  const smallest = Math.min(...values);
  const [unit, unitName] = axisUnit(largest, base);
  const span = Math.max(largest - smallest, largest * 0.1, 1);
  const middle = (largest + smallest) / 2;
  // 上下に、幅の 1 割ずつの余白
  const low = Math.max(middle - span * 0.6, 0);
  const high = middle + span * 0.6;
  const rough = (high - low) / 4;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = Math.max(([1, 2, 5, 10].find((n) => n * power >= rough) ?? 10) * power, 1);
  const min = Math.floor(low / step) * step;
  const count = Math.max(Math.ceil((high - min) / step), 1);
  return { min, max: min + step * count, unit, unitName, ticks: Array.from({ length: count + 1 }, (_, i) => min + i * step) };
}

/** 縦軸の目盛り。切りのよい値で、4 つ前後に区切る。 */
export function axisFor(largest: number, base = "円"): Axis {
  const [unit, unitName] = axisUnit(largest, base);
  const rough = Math.max(largest, 1) / unit / 4;
  const power = 10 ** Math.floor(Math.log10(rough));
  const step = ([1, 2, 2.5, 5, 10].find((n) => n * power >= rough) ?? 10) * power * unit;
  const count = Math.max(Math.ceil(largest / step), 1);
  return { max: step * count, unit, unitName, ticks: Array.from({ length: count + 1 }, (_, i) => i * step) };
}

/** rough 以上で、いちばん小さい、切りのよい間隔（1・2・2.5・5 と、その 10 倍・100 倍…の整数） */
function roundStep(rough: number): number {
  const power = 10 ** Math.floor(Math.log10(Math.max(rough, 1)));
  return [1, 2, 2.5, 5].map((n) => n * power).find((step) => step >= rough && Number.isInteger(step)) ?? 10 * power;
}

/**
 * 左右 2 本の縦軸の目盛り（docs/adr/0091-past-order-points.md）。0 から始め、どちらも切りのよい間隔で、4〜6 つの同じ数に区切る
 * （1 本の横の線を、どちらの軸でも読める）。区切る数は、上の空きが少ないものを選ぶ。左の軸が主役なので、左の空きを重く見る。
 */
export function pairedAxes(left: number, right: number): { left: number[]; right: number[] } {
  const [tallest, rightmost] = [Math.max(left, 1), Math.max(right, 1)];
  const [best] = [4, 5, 6]
    .map((count) => {
      const steps = { left: roundStep(tallest / count), right: roundStep(rightmost / count) };
      return { count, steps, filled: (tallest / (steps.left * count)) ** 3 * (rightmost / (steps.right * count)) };
    })
    .sort((a, b) => b.filled - a.filled);
  const ticks = (step = 1) => Array.from({ length: (best?.count ?? 4) + 1 }, (_, i) => i * step);
  return { left: ticks(best?.steps.left), right: ticks(best?.steps.right) };
}
