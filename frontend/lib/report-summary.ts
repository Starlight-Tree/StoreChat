// レポートの要点と、「くわしく質問する」の質問文（docs/adr/0044-report-summary-line.md）。
// API が返した数から、決まった型で文を組む。AI は呼ばない。数の丸めは、同じページの指標と同じ。
import type { MonthlyReport } from "./api";
import { formatAmount, formatGrowth, growthInWords, formatPercent, partialDay, reportMonthLabel } from "./format";

/** レポートのページ（左の欄の 4 項目） */
export type ReportView = "sales" | "products" | "stock" | "members";

type Store = MonthlyReport["stores"][number];
type Ranked = { name: string; value: number };

/**
 * 値がある店舗のうち、いちばん大きい店舗と小さい店舗。同じ値なら、先に並ぶ方（店舗の番号が小さい方）。
 * 比べられる店舗が 2 つ未満か、全部が同じ値なら、なし。
 */
function extremes(stores: Store[], value: (store: Store) => number | undefined): { high: Ranked; low: Ranked } | undefined {
  let high: Ranked | undefined;
  let low: Ranked | undefined;
  for (const store of stores) {
    const found = value(store);
    if (found === undefined) continue;
    const item = { name: store.store_name, value: found };
    if (!high || item.value > high.value) high = item;
    if (!low || item.value < low.value) low = item;
  }
  return high && low && high !== low ? { high, low } : undefined;
}

/** 店舗どうしを比べるのは、本部が全店舗を見るときだけ。店舗を選んだときと店長には、ほかの店舗の数が届いていない */
const compares = (report: MonthlyReport) => report.scope === undefined && report.stores.length > 1;

/** 比べた相手の呼び方。データが月の途中までの月は、前年の同じ日まで（docs/adr/0088-month-to-date.md） */
export function lastYearName({ period }: MonthlyReport): string {
  const last = partialDay(period);
  return last === undefined ? "前年" : last === 1 ? "前年の同じ日" : "前年の同じ期間";
}

/** 「前年より 3.9% 増」の形。丸めて 0 なら「前年と同じ（±0.0%）」。月の途中までなら「前年の同じ期間より 3.9% 増」 */
export function againstLastYear(report: MonthlyReport, ratio: number): string {
  const text = growthInWords(ratio);
  return lastYearName(report) + (text.startsWith("±") ? `と同じ（${text}）` : `より ${text}`);
}

function sales(report: MonthlyReport): string[] {
  const { total, stores } = report;
  const parts: string[] = [];
  if (total.sales_yoy !== undefined) parts.push(`売上は${againstLastYear(report, total.sales_yoy)}。`);
  if (compares(report)) {
    const found = extremes(stores, (store) => store.figures.sales_yoy);
    if (found) parts.push(`伸びが大きいのは${found.high.name}（${formatGrowth(found.high.value)}）、小さいのは${found.low.name}（${formatGrowth(found.low.value)}）。`);
    return parts;
  }
  // 1 店舗だけを見ているときは、売上を客数と客単価に分けて見せる
  const split = [
    total.customers_yoy === undefined ? undefined : `客数は ${formatGrowth(total.customers_yoy)}`,
    total.spend_yoy === undefined ? undefined : `客単価は ${formatGrowth(total.spend_yoy)}`,
  ].filter((part) => part !== undefined);
  if (split.length > 0) parts.push(`${split.join("、")}。`);
  return parts;
}

function products(report: MonthlyReport): string[] {
  const parts: string[] = [];
  const best = report.classes.find((item) => item.class === "A");
  if (best && best.products > 0 && best.sales_share !== undefined) parts.push(`売上の ${formatPercent(best.sales_share)} を、A ランクの ${formatAmount(best.products)} 商品が占める。`);
  const worst = report.stockouts[0];
  if (worst && worst.stockout_days > 0) parts.push(`欠品が多いのは${worst.product_name}（${formatAmount(worst.stockout_days)} 日）。`);
  return parts;
}

function stock(report: MonthlyReport): string[] {
  const parts: string[] = [];
  if (report.total.stockout_rate !== undefined) parts.push(`欠品率は ${formatPercent(report.total.stockout_rate, 2)}。`);
  const found = compares(report) ? extremes(report.stores, (store) => store.figures.stockout_rate) : undefined;
  if (found) parts.push(`高いのは${found.high.name}（${formatPercent(found.high.value, 2)}）。`);
  return parts;
}

function members(report: MonthlyReport): string[] {
  const parts: string[] = [];
  if (report.total.repeat_rate !== undefined) parts.push(`リピート率は ${formatPercent(report.total.repeat_rate)}。`);
  const found = compares(report) ? extremes(report.stores, (store) => store.figures.repeat_rate) : undefined;
  if (found) parts.push(`高いのは${found.high.name}（${formatPercent(found.high.value)}）、低いのは${found.low.name}（${formatPercent(found.low.value)}）。`);
  return parts;
}

const SUMMARY: Record<ReportView, (report: MonthlyReport) => string[]> = { sales, products, stock, members };

/** そのページの要点。要る数がない句は省き、句が 1 つも残らなければ null（行を出さない） */
export function reportSummary(view: ReportView, report: MonthlyReport): string | null {
  const parts = SUMMARY[view](report);
  return parts.length > 0 ? parts.join("") : null;
}

/**
 * ページごとの質問文（month は "2026-11"）。質問カタログの言い方に、月と、1 店舗だけのときは店舗の名前を入れる。
 * API に登録した文と同じにする（docs/adr/0084-verified-questions.md。組の表は backend/internal/chat/testdata/button-questions.json）
 */
export function viewQuestion(view: ReportView, month: string, store?: string): string {
  const label = reportMonthLabel(month);
  const place = store ? `${store}の` : "";
  switch (view) {
    case "sales":
      return `${label}の${place || "店舗別の"}売上を、前年の同じ月と比べて`;
    case "products":
      return `${label}の${place}売れ筋と死に筋の上位 10 件を教えて`;
    case "stock":
      return `${label}に${store ? `${store}で` : ""}欠品が多い商品を教えて`;
    case "members":
      // 地域ごとのリピート率は、全店舗のときだけ聞ける
      return store ? `${label}の${place}客数と客単価を教えて` : `${label}のリピート客の割合は、地域ごとにどう違う？`;
  }
}

/** 「くわしく質問する」で入力欄に入れる質問文 */
export const reportQuestion = (view: ReportView, report: MonthlyReport) => viewQuestion(view, report.month, report.scope?.store_name);

/** 質問のボタン。name がボタンの文字、question が送る質問 */
export type AskItem = { name: string; question: string };

/** 「なぜ？」で送る質問（docs/adr/0080-why-sales-changed.md）。前の年と比べられないときは undefined */
export function whyAsk(report: MonthlyReport): AskItem | undefined {
  const ratio = report.total.sales_yoy;
  if (ratio === undefined) return undefined;
  const store = report.scope ? `${report.scope.store_name}の` : "";
  return { name: "なぜ？", question: `${reportMonthLabel(report.month)}の${store}売上が、前年の同じ月より${ratio < 1 ? "減った" : "増えた"}のはなぜ？` };
}

/** まとめの売上の行の下に並べる質問（docs/adr/0070-home-grid.md）。大事な順。店長には、担当の店舗の名前を入れ、店舗別は出さない。why は、売上の行の下に置くときだけ true */
export function digestAsks(report: MonthlyReport, why: boolean): AskItem[] {
  const month = reportMonthLabel(report.month);
  const store = report.scope ? `${report.scope.store_name}の` : "";
  const sales = (by: string) => `${month}の${store}${by}の売上を、前年の同じ月と比べて`;
  const reason = why ? whyAsk(report) : undefined;
  return [
    ...(reason ? [reason] : []),
    ...(report.scope ? [] : [{ name: "どの店舗で？", question: sales("店舗別") }]),
    { name: "どのカテゴリで？", question: sales("カテゴリ別") },
    { name: "どの時間帯で？", question: sales("時間帯別") },
    { name: "月別の推移は？", question: `直近 12 か月の、${store}月別の売上を見せて` },
    { name: "売れ筋と死に筋は？", question: reportQuestion("products", report) },
    { name: "欠品が多い商品は？", question: reportQuestion("stock", report) },
    { name: "牛乳はこれからどのくらい売れる？", question: "牛乳の、これから 4 週間の販売数の予測を見せて" },
  ];
}
