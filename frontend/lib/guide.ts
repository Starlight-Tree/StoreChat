// ガイドの流れ（docs/adr/0019-guide-mode.md）。選んだ内容から、次の質問と、API に送る条件を決める。
// 数字は計算しない。選べる値は、API の `GET /catalog` と、ここの決まりだけ。API も同じ値を検査する。
import type { Catalog, Comparison, GuidePeriod, GuideRequest, GuideStep, GuideTopic, ProductFilter, SalesDimension } from "@/lib/api";

/** 会話に出す、ガイドの途中の行。said は答え済みの質問と選んだもの（出した順）、asking は今の質問。 */
export type GuideTalk = { said: GuideStep[]; asking?: string };

export const NO_TALK: GuideTalk = { said: [] };

export type StepId = "topic" | "groupBy" | "groupBy2" | "period" | "compare" | "n" | "month" | "category" | "product" | "store" | "days";

export type Option = { value: string; label: string };

export type Step = { id: StepId; prompt: string; options: Option[] };

/** 選んだもの 1 つ。label は、決めた内容の並びに出す文字。 */
export type Picked = { id: StepId; value: string; label: string };

export type Answers = {
  topic?: GuideTopic;
  /** 売上の 1 つ目の切り口（「どう分けて見ますか？」の答え） */
  first?: SalesDimension;
  /** 売上の切り口。2 つ目まで聞き終えたら入る（分けないなら 1 つ） */
  groupBy?: SalesDimension[];
  period?: GuidePeriod;
  compare?: Comparison | "";
  /** 売上を絞る商品（docs/adr/0071-product-sales.md）。次の質問の候補が引き継ぐ。ガイドの選択肢にはない */
  filter?: ProductFilter;
  n?: 5 | 10 | 20;
  month?: string;
  category?: number;
  product?: number;
  /** 空なら全店舗の合計 */
  store?: number | "";
  days?: 7 | 14 | 28;
};

const TOPICS: { value: GuideTopic; label: string }[] = [
  { value: "sales", label: "売上" },
  { value: "ranking", label: "売れ筋・死に筋" },
  { value: "inventory", label: "在庫の回転率" },
  { value: "stockouts", label: "欠品が多い商品" },
  { value: "spend", label: "客数と客単価" },
  { value: "repeat", label: "リピート率" },
  { value: "forecast", label: "販売数の予測" },
  { value: "forecast_accuracy", label: "予測の当たり具合" },
];

const DIMENSIONS: { value: SalesDimension; label: string }[] = [
  { value: "month", label: "月別" },
  { value: "store", label: "店舗別" },
  { value: "hour", label: "時間帯別" },
  { value: "region", label: "地域別" },
  { value: "category", label: "カテゴリ別" },
  { value: "product", label: "商品別" },
];

const PERIODS: { value: GuidePeriod; label: string }[] = [
  { value: "this_month", label: "今月" },
  { value: "last_month", label: "先月" },
  { value: "last_3_months", label: "直近 3 か月" },
  { value: "last_4_weeks", label: "直近 4 週" },
];

const COMPARISONS: { value: Comparison; label: string; short: string }[] = [
  { value: "previous_month", label: "前の月と比べる", short: "前月比" },
  { value: "previous_year", label: "前の年の同じ月と比べる", short: "前年同月比" },
];

const SIZES = [5, 10, 20] as const;
const DAYS = [7, 14, 28] as const;

const label = (list: { value: string; label: string }[], value: string) => list.find((item) => item.value === value)?.label ?? value;

/** 送って残す steps の上限（openapi.yaml の GuideRequest.steps の maxItems と同じ）。超えたら、新しいほうだけを送る（ADR-0019）。 */
export const MAX_SAVED_STEPS = 30;

/** 店長かどうか。API が担当の店舗の番号を返したときだけ（店舗の数では決めない。ADR-0019）。 */
export const isLimited = (catalog: Catalog) => catalog.assigned_store_id !== undefined;

/** 時間帯は、カテゴリ・商品と組み合わせられない（API と同じ決まり）。 */
const clashes = (a: SalesDimension, b: SalesDimension) =>
  (a === "hour" && (b === "category" || b === "product")) || (b === "hour" && (a === "category" || a === "product"));

/** 2 つ目の切り口の選択肢: 「分けない」と、1 つ目と組み合わせられる切り口。 */
function secondOptions(first: SalesDimension): Option[] {
  const rest = DIMENSIONS.filter(({ value }) => value !== first && !clashes(first, value));
  return [{ value: "", label: "分けない" }, ...rest.map(({ value, label }) => ({ value, label }))];
}

/** 月の選択肢: 今月・先月と、その前の何か月か（データがある範囲の中）。 */
function monthOptions(catalog: Catalog): Option[] {
  const [year, month] = catalog.data_period.to.split("-").map(Number) as [number, number];
  const first = catalog.data_period.from.slice(0, 7);
  const options: Option[] = [
    { value: "this_month", label: `今月（${year}年${month}月）` },
    { value: "last_month", label: "先月" },
  ];
  for (let back = 2; back <= 5; back++) {
    const day = new Date(Date.UTC(year, month - 1 - back, 1));
    const value = `${day.getUTCFullYear()}-${String(day.getUTCMonth() + 1).padStart(2, "0")}`;
    if (value < first) break;
    options.push({ value, label: `${day.getUTCFullYear()}年${day.getUTCMonth() + 1}月` });
  }
  return options;
}

/** 売上は、月の切り口がなく、期間が 1 つの月の中なら、前の月・前の年と比べられる。 */
const canCompare = (a: Answers) =>
  !a.groupBy?.includes("month") && (a.period === "this_month" || a.period === "last_month");

const monthLabel = (value: string, catalog: Catalog) =>
  monthOptions(catalog).find((option) => option.value === value)?.label ?? value;

/** 次に聞くこと。なければ、条件がそろっている。 */
export function nextStep(a: Answers, catalog: Catalog): Step | undefined {
  const period = (): Step => ({ id: "period", prompt: "いつの数字ですか？", options: PERIODS });
  const month = (): Step => ({ id: "month", prompt: "いつの月ですか？", options: monthOptions(catalog) });
  if (!a.topic) {
    const topics = isLimited(catalog) ? TOPICS.filter((topic) => topic.value !== "repeat") : TOPICS;
    return { id: "topic", prompt: "何の数字を見ますか？", options: topics };
  }
  switch (a.topic) {
    case "sales":
      if (!a.first) return { id: "groupBy", prompt: "どう分けて見ますか？", options: DIMENSIONS.map(({ value, label }) => ({ value, label })) };
      if (!a.groupBy) return { id: "groupBy2", prompt: "もう 1 つ分けますか？", options: secondOptions(a.first) };
      if (!a.period) return period();
      if (a.compare === undefined && canCompare(a)) {
        return {
          id: "compare",
          prompt: "ほかの月と比べますか？",
          options: [{ value: "", label: "比べない" }, ...COMPARISONS],
        };
      }
      return undefined;
    case "ranking":
      if (!a.period) return period();
      if (!a.n) return { id: "n", prompt: "何件ずつ見ますか？", options: SIZES.map((n) => ({ value: String(n), label: `上位・下位 ${n} 件` })) };
      return undefined;
    case "inventory":
    case "stockouts":
    case "spend":
    case "repeat":
      return a.month === undefined ? month() : undefined;
    case "forecast":
      if (a.category === undefined) {
        return { id: "category", prompt: "どのカテゴリですか？", options: catalog.categories.map((c) => ({ value: String(c.category_id), label: c.category_name })) };
      }
      if (a.product === undefined) {
        const products = catalog.products.filter((p) => p.category_id === a.category);
        return { id: "product", prompt: "どの商品ですか？", options: products.map((p) => ({ value: String(p.product_id), label: p.product_name })) };
      }
      if (a.store === undefined && !isLimited(catalog)) {
        return {
          id: "store",
          prompt: "どの店舗ですか？",
          options: [{ value: "", label: "全店舗の合計" }, ...catalog.stores.map((s) => ({ value: String(s.store_id), label: s.store_name }))],
        };
      }
      if (!a.days) return { id: "days", prompt: "何日先まで見ますか？", options: DAYS.map((d) => ({ value: String(d), label: `${d} 日先まで` })) };
      return undefined;
    default:
      return undefined;
  }
}

/** 選んだものの並びから、条件を作る。 */
export function answersOf(picked: Picked[]): Answers {
  const a: Answers = {};
  for (const { id, value } of picked) {
    switch (id) {
      case "topic": a.topic = value as GuideTopic; break;
      case "groupBy": a.first = value as SalesDimension; break;
      case "groupBy2": a.groupBy = value === "" ? [a.first!] : [a.first!, value as SalesDimension]; break;
      case "period": a.period = value as GuidePeriod; break;
      case "compare": a.compare = value as Comparison | ""; break;
      case "n": a.n = Number(value) as 5 | 10 | 20; break;
      case "month": a.month = value as string; break;
      case "category": a.category = Number(value); break;
      case "product": a.product = Number(value); break;
      case "store": a.store = value === "" ? "" : Number(value); break;
      case "days": a.days = Number(value) as 7 | 14 | 28; break;
    }
  }
  return a;
}

/** 選んだ内容を、決めた内容の並びに出す文字にする。 */
export function pickedLabel(step: Step, value: string, catalog: Catalog): string {
  if (step.id === "compare" && value === "") return "比べない";
  return step.options.find((option) => option.value === value)?.label ?? monthLabel(value, catalog);
}

/** API に送る条件。種類に要る項目だけを入れる。 */
export function toRequest(a: Answers): GuideRequest {
  switch (a.topic) {
    case "sales":
      return {
        topic: "sales",
        group_by: a.groupBy,
        period: a.period,
        ...(a.compare ? { compare: a.compare } : {}),
        ...(a.filter ? { product_ids: a.filter.products.map((product) => product.product_id) } : {}),
        ...(a.filter?.word ? { product_word: a.filter.word } : {}),
      };
    case "ranking":
      return { topic: "ranking", period: a.period, n: a.n };
    case "forecast":
      return { topic: "forecast", product_id: a.product, days: a.days, ...(a.store ? { store_id: a.store } : {}) };
    case "forecast_accuracy":
      return { topic: "forecast_accuracy" };
    default:
      return { topic: a.topic!, month: a.month };
  }
}

/** 半角で終わる名前（「牛乳 1L」）の後ろには、空白を足す（API と同じ） */
const spaced = (name: string) => (/[\x00-\x7f]$/.test(name) ? `${name} ` : name);

/** 売上の対象の呼び方。2 つ以上の商品を、商品別に分けずに見るのは「合計」 */
function salesSubject({ filter, groupBy }: Answers): string {
  if (!filter) return "売上";
  return `${spaced(filter.label)}の売上${filter.products.length > 1 && !groupBy!.includes("product") ? "の合計" : ""}`;
}

const monthText = (month: string | undefined) => {
  if (!month) return "最新の月";
  if (month === "this_month") return "今月";
  if (month === "last_month") return "先月";
  return `${month.slice(0, 4)}年${Number(month.slice(5))}月`;
};

/** 選んだ内容を文にする。履歴の題名と同じ文（API の chat.GuideRequest.question と合わせる）。 */
export function guideQuestion(a: Answers, catalog: Catalog): string {
  switch (a.topic) {
    case "sales": {
      const dims = a.groupBy!.map((d) => label(DIMENSIONS, d)).join("・");
      const compare = a.compare ? `・${COMPARISONS.find((c) => c.value === a.compare)?.short}` : "";
      return `${salesSubject(a)}を、${dims}に見る（${label(PERIODS, a.period!)}${compare}）`;
    }
    case "ranking":
      return `売れ筋・死に筋を見る（${label(PERIODS, a.period!)}・上位 ${a.n} 件）`;
    case "inventory":
      return `店舗ごとの在庫の回転率を見る（${monthText(a.month)}）`;
    case "stockouts":
      return `欠品が多い商品を見る（${monthText(a.month)}）`;
    case "spend":
      return `店舗ごとの客単価を見る（${monthText(a.month)}）`;
    case "repeat":
      return `地域ごとのリピート率を見る（${monthText(a.month)}）`;
    case "forecast": {
      const product = catalog.products.find((p) => p.product_id === a.product)?.product_name ?? "";
      const store = a.store ? catalog.stores.find((s) => s.store_id === a.store)?.store_name : isLimited(catalog) ? catalog.stores[0]?.store_name : undefined;
      const subject = store ? `${store}の${product}` : product;
      return `${spaced(subject)}の販売数の予測を見る（${a.days} 日先まで）`;
    }
    default:
      return "予測の当たり具合を見る";
  }
}
