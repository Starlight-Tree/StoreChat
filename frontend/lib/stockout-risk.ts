import type { StockoutRiskResult } from "@/lib/api";
import { formatAmount } from "@/lib/format";
import type { AskItem } from "@/lib/report-summary";

/** 発注点の一覧（レポートの「在庫」の「発注点」のタブ）。欠品リスクの件数の行き先 */
export const REORDER_TAB = "/reports#stock-reorder";

type View = StockoutRiskResult["view"];

/** 欠品リスクが高い商品について聞く質問（docs/adr/0081-ask-about-stockout-risk.md）。まとめのボタンと、答えの下の候補の両方が使う */
const QUESTIONS: Record<View, string> = {
  products: "欠品リスクが高い商品は？",
  reasons: "欠品リスクが高いのはなぜ？",
  stores: "欠品リスクが高い商品は、どの店舗に多い？",
  deadlines: "欠品リスクが高い商品は、いつまでに発注すればいい？",
};

/** 1 店舗だけのとき（store）は、店舗の名前を入れる */
const riskQuestion = (view: View, store?: string) => (store ? `${store}で、${QUESTIONS[view]}` : QUESTIONS[view]);

/** 答えの下の候補。1 店舗だけのときは、「どの店舗に多い？」を除く。answered は、もう答えた切り口 */
export const riskQuestions = (store?: string, answered?: View): string[] =>
  (Object.keys(QUESTIONS) as View[]).filter((view) => view !== answered && !(store && view === "stores")).map((view) => riskQuestion(view, store));

/**
 * まとめの在庫の行の下のボタン。「どの商品が？」は、上の 3 件が答えているので出さない。
 * 「なぜ？」は、3 件の理由から答える。店舗と発注の期限は、上の 3 件でなく全部の話なので、全部の件数を書いたリンク（riskLink）のあとに置く
 */
export function riskAsks(store?: string): AskItem[] {
  return [
    { name: "なぜ？", question: riskQuestion("reasons", store) },
    ...(store ? [] : [{ name: "どの店舗に多い？", question: riskQuestion("stores") }]),
    { name: "いつまでに発注？", question: riskQuestion("deadlines", store) },
  ];
}

/** 「なぜ？」の次に置く、発注点の一覧へのリンク。何の件数かを、ボタンの名前で伝える */
export const riskLink = (count: number) => ({ name: `欠品リスクが高い ${formatAmount(count)} 件を見る`, href: REORDER_TAB });
