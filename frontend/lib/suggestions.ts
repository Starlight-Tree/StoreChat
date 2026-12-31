// 答えのあとに出す、次の質問の候補（docs/adr/0020-next-suggestions.md）。
// いまの結果の条件を 1 つだけ変えたものを、ガイドの条件（GuideRequest）と質問の文にする。AI は呼ばない。
// 数字は計算しない。候補を押すと、ガイドと同じ POST /guide で答える。
import type { Catalog, ChatResponse, GuidePeriod, GuideRequest, Period } from "@/lib/api";
import { guideQuestion, isLimited, toRequest, type Answers } from "@/lib/guide";
import { viewQuestion, type ReportView } from "@/lib/report-summary";
import { REORDER_TAB, riskQuestions } from "@/lib/stockout-risk";

/** request があればガイドの条件で答え、question があれば文章の質問として送り、href があればそのページを開く。どれもなければ、ガイドの入口（押すと、ガイドが開く）。 */
export type Suggestion = { label: string; request?: GuideRequest; question?: string; href?: string };

/** 質問の例。まとめに売上の行が無いときの最初の画面に全部（docs/adr/0070-home-grid.md）、答え以外の返事の下に最初の 2 つを出す（docs/adr/0037-guided-replies.md） */
export const EXAMPLES = [
  "月別の店舗売上を見せて",
  "今月の時間帯別の売上は、先月と比べてどう？",
  "先月の売れ筋と死に筋の上位 10 件を教えて",
  "欠品が多い商品を教えて",
  "牛乳の、これから 4 週間の販売数の予測を見せて",
];

/** 出す数の上限 */
const LIMIT = 3;
const DAYS = [7, 14, 28] as const;
const SIZES = [5, 10, 20] as const;
const guideEntry: Suggestion = { label: "選んで質問する" };
/** 文章の質問として送る候補 */
const asQuestion = (question: string): Suggestion => ({ label: question, question });

type Day = string; // YYYY-MM-DD
type Month = string; // YYYY-MM

const asDate = (day: Day) => new Date(`${day}T00:00:00Z`);
const asDay = (date: Date): Day => date.toISOString().slice(0, 10);
const monthOf = (day: Day): Month => day.slice(0, 7);

function shiftMonth(month: Month, by: number): Month {
  const [year, number] = month.split("-").map(Number) as [number, number];
  const date = new Date(Date.UTC(year, number - 1 + by, 1));
  return `${date.getUTCFullYear()}-${String(date.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** その月の最後の日 */
function lastOfMonth(month: Month): Day {
  const [year, number] = month.split("-").map(Number) as [number, number];
  return asDay(new Date(Date.UTC(year, number, 0)));
}

/** 結果の期間を、データの最終日を基準にした言い方に当てはめる（API の ResolvePeriod と同じ決まり）。当てはまらなければ undefined。 */
function periodName(period: Period, catalog: Catalog): GuidePeriod | undefined {
  const last = catalog.data_period.to;
  const thisMonth = monthOf(last);
  const before = shiftMonth(thisMonth, -1);
  const names: [GuidePeriod, Period][] = [
    ["this_month", { from: `${thisMonth}-01`, to: last }],
    ["last_month", { from: `${before}-01`, to: lastOfMonth(before) }],
    ["last_3_months", { from: `${shiftMonth(thisMonth, -2)}-01`, to: last }],
    ["last_4_weeks", { from: asDay(new Date(asDate(last).getTime() - 27 * 86_400_000)), to: last }],
  ];
  return names.find(([, range]) => range.from === period.from && range.to === period.to)?.[0];
}

/** 月を、「今月」「先月」か、YYYY-MM にする（質問の文を、ガイドと同じにする）。 */
function monthName(month: Month, catalog: Catalog): string {
  const thisMonth = monthOf(catalog.data_period.to);
  if (month === thisMonth) return "this_month";
  if (month === shiftMonth(thisMonth, -1)) return "last_month";
  return month;
}

/** データのある月か */
const hasData = (month: Month, catalog: Catalog) => month >= monthOf(catalog.data_period.from) && month <= monthOf(catalog.data_period.to);

/** 期間が 1 つの月の中なら、その月 */
const singleMonth = (period: Period): Month | undefined => (monthOf(period.from) === monthOf(period.to) ? monthOf(period.from) : undefined);

const isMonthly = (period: GuidePeriod | undefined): period is "this_month" | "last_month" => period === "this_month" || period === "last_month";

/**
 * 会話の答え（聞いた順）から、次の質問の候補を作る。いちばん新しい答えが計算方法の説明なら、
 * 説明した結果（それより前の、いちばん新しい結果）から作る。
 */
export function suggestNext(replies: ChatResponse[], catalog: Catalog): Suggestion[] {
  const last = replies[replies.length - 1];
  if (!last) return [];
  if (last.result?.kind !== "calculation") return suggest(last, catalog);
  const explained = [...replies].reverse().find((reply) => reply.result && reply.result.kind !== "calculation");
  return explained ? suggest(explained, catalog) : [];
}

type Result = NonNullable<ChatResponse["result"]>;

/** 答えの種類と、同じことを聞く質問（レポートの「くわしく質問する」） */
const ASKED: Partial<Record<Result["kind"], ReportView>> = { sales: "sales", sales_change: "sales", ranking: "products", stockouts: "stock", spend: "members", repeat: "members" };

/**
 * 本部が 1 店舗だけの答えを見たあとの候補（docs/adr/0084-verified-questions.md）。同じ店舗の、登録した質問を、もう答えたものを除いて出す。
 * ガイドの条件には店舗が無いので、使わない。月は、結果の期間の最後の月。月の無い答え（予測など）は undefined
 */
function storeQuestions(result: Result, store: string): Suggestion[] | undefined {
  const month = "month" in result ? result.month : "period" in result ? monthOf(result.period.to) : undefined;
  if (!month) return undefined;
  const views: ReportView[] = ["sales", "products", "stock", "members"];
  return views.filter((view) => view !== ASKED[result.kind]).slice(0, LIMIT).map((view) => asQuestion(viewQuestion(view, month, store)));
}

/** 1 つの答えのあとの候補。出せるものを、決まった順に 3 つまで。 */
export function suggest(reply: ChatResponse, catalog: Catalog): Suggestion[] {
  // 断りと聞き返しは、ガイドの入口だけ
  // 利用の上限の断りには、質問の例を出さない（押しても断られる）
  if (reply.outcome === "refused_limit") return [guideEntry];
  if (reply.outcome !== "answered") return [...EXAMPLES.slice(0, 2).map(asQuestion), guideEntry];
  const result = reply.result;
  if (!result) return [];
  const limited = isLimited(catalog);
  const own = !limited && reply.store_scope ? storeQuestions(result, reply.store_scope.store_name) : undefined;
  if (own) return own;
  const make = (a: Answers): Suggestion => ({ label: guideQuestion(a, catalog), request: toRequest(a) });
  const list: (Suggestion | undefined)[] = [];

  switch (result.kind) {
    case "sales": {
      const period = periodName(result.period, catalog);
      const groupBy = result.group_by;
      const byMonth = groupBy.includes("month");
      const only = (dimension: string) => groupBy.length === 1 && groupBy[0] === dimension;
      const ranking = (name: GuidePeriod | undefined) => (name ? make({ topic: "ranking", period: name, n: 10 }) : undefined);
      // 商品で絞った結果なら、同じ商品のまま。カテゴリの混ざる商品は合計しないので、商品別だけ（docs/adr/0071-product-sales.md）
      const filter = result.product_filter;
      const categoryOf = (id: number) => catalog.products.find((product) => product.product_id === id)?.category_id;
      const mixed = new Set(filter?.products.map((product) => categoryOf(product.product_id))).size > 1;
      const sales = (a: Pick<Answers, "groupBy" | "period" | "compare">) =>
        mixed && !a.groupBy?.includes("product") ? undefined : make({ topic: "sales", ...a, filter });
      if (result.compare) {
        // 比べている: 前の月と比べていたら、前の年へ
        if (result.compare === "previous_month" && isMonthly(period)) list.push(sales({ groupBy, period, compare: "previous_year" }));
        list.push(sales({ groupBy: ["month"], period: "last_3_months" }));
        list.push(ranking(period));
      } else if (isMonthly(period)) {
        // 今月か先月で、比べていない
        if (!byMonth) list.push(sales({ groupBy, period, compare: "previous_month" }));
        // 時間帯別の売上は商品ごとに持っていないので、商品で絞った結果では、代わりに店舗別を出す
        if (filter ? !only("store") && !limited : !only("hour")) list.push(sales({ groupBy: [filter ? "store" : "hour"], period }));
        list.push(ranking(period));
      } else {
        // そのほかの期間
        if (!(only("month") && period === "last_3_months")) list.push(sales({ groupBy: ["month"], period: "last_3_months" }));
        // 店長の店舗別は 1 行だけで、元の答えと変わらないので出さない
        if (period && !only("store") && !limited) list.push(sales({ groupBy: ["store"], period }));
        list.push(ranking(period));
      }
      break;
    }
    case "ranking": {
      const period = periodName(result.period, catalog);
      const n = SIZES.find((size) => size === result.top.length) ?? 10;
      const month = singleMonth(result.period);
      if (month && hasData(month, catalog)) list.push(make({ topic: "stockouts", month: monthName(month, catalog) }));
      if (period && n !== 20) list.push(make({ topic: "ranking", period, n: 20 }));
      // ガイドの期間の言い方に「その前の月」はない。今月の次に、先月へ進めるだけ
      if (period === "this_month") list.push(make({ topic: "ranking", period: "last_month", n }));
      break;
    }
    case "inventory": {
      const month = result.month;
      const before = shiftMonth(month, -1);
      list.push(make({ topic: "stockouts", month: monthName(month, catalog) }));
      if (hasData(before, catalog)) list.push(make({ topic: "inventory", month: monthName(before, catalog) }));
      list.push(make({ topic: "spend", month: monthName(month, catalog) }));
      break;
    }
    case "stockouts": {
      const month = result.month;
      const before = shiftMonth(month, -1);
      const name = monthName(month, catalog);
      list.push(make({ topic: "inventory", month: name }));
      if (hasData(before, catalog)) list.push(make({ topic: "stockouts", month: monthName(before, catalog) }));
      if (name === "this_month" || name === "last_month") list.push(make({ topic: "ranking", period: name, n: 10 }));
      break;
    }
    case "spend": {
      const month = result.month;
      const before = shiftMonth(month, -1);
      const name = monthName(month, catalog);
      if (!limited) list.push(make({ topic: "repeat", month: name }));
      if (hasData(before, catalog)) list.push(make({ topic: "spend", month: monthName(before, catalog) }));
      if (!limited && (name === "this_month" || name === "last_month")) list.push(make({ topic: "sales", groupBy: ["store"], period: name }));
      break;
    }
    case "repeat": {
      const month = result.month;
      const before = shiftMonth(month, -1);
      if (hasData(before, catalog)) list.push(make({ topic: "repeat", month: monthName(before, catalog) }));
      list.push(make({ topic: "spend", month: monthName(month, catalog) }));
      break;
    }
    case "forecast": {
      const productId = result.product.product_id;
      list.push(make({ topic: "forecast_accuracy" }));
      // 商品の名前を、選択肢から引く。なければ、質問の文を作れない
      if (catalog.products.some((product) => product.product_id === productId)) {
        const store = limited ? undefined : result.store?.store_id;
        const days = DAYS.find((d) => d === result.horizon_days);
        list.push(make({ topic: "forecast", product: productId, store, days: days === 28 ? 7 : 28 }));
        if (store) list.push(make({ topic: "forecast", product: productId, store: "", days: days ?? 28 }));
      }
      break;
    }
    case "stockout_risk": {
      // 残りの切り口の質問と、一覧（docs/adr/0081-ask-about-stockout-risk.md）
      const store = result.store_name ?? reply.store_scope?.store_name;
      return [...riskQuestions(store, result.view).map(asQuestion), { label: "発注点の一覧を見る", href: REORDER_TAB }];
    }
    case "forecast_accuracy":
      // 商品を選ぶ必要があるので、ガイドの入口
      return [guideEntry];
    default:
      // 計算方法の説明のあとには、出さない
      return [];
  }
  return list.filter((item): item is Suggestion => item !== undefined).slice(0, LIMIT);
}
