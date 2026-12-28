import type { StockoutRiskResult } from "@/lib/api";
import type { AskItem } from "@/lib/report-summary";

/** 発注点の一覧（レポートの「在庫」の「発注点」のタブ）。切れるおそれの件数の行き先 */
export const REORDER_TAB = "/reports#stock-reorder";

type View = StockoutRiskResult["view"];

/** 切れるおそれが高い商品について聞く質問（docs/adr/0081-ask-about-stockout-risk.md）。まとめのボタンと、答えの下の候補の両方が使う */
const ASKS: { view: View; name: string; question: string }[] = [
  { view: "products", name: "どの商品が？", question: "切れるおそれが高い商品は？" },
  { view: "reasons", name: "なぜ？", question: "切れるおそれが高いのはなぜ？" },
  { view: "stores", name: "どの店舗で？", question: "切れるおそれが高い商品は、どの店舗に多い？" },
  { view: "deadlines", name: "いつまでに発注？", question: "切れるおそれが高い商品は、いつまでに発注すればいい？" },
];

/** 質問の並び。1 店舗だけのとき（store）は、店舗の名前を入れ、「どの店舗で？」を除く。answered は、もう答えた切り口 */
export const riskAsks = (store?: string, answered?: View): AskItem[] =>
  ASKS.filter(({ view }) => view !== answered && !(store && view === "stores")).map(({ name, question }) => ({
    name,
    question: store ? `${store}で、${question}` : question,
  }));
