import type { A3ReportRequest, ChatResponse, GuideRequest, GuideStep } from "@/lib/api";

// guide があるのは、ガイドで選んだ質問（送り直すときも、ガイドの条件で送る）。steps があるのは、ガイドの質問と選んだものを会話に出すもの（question は履歴の題で、会話には出さない）
// askedAt は、送った日時（過去の会話は、API が返す値）
// ガイドの途中でした文章の質問は、そこまでのガイドの行の下に出す。at は、前に出ていた行の数（ガイドを続けているあいだ）。
// lead は、結果が出たあとに、その質問の前に残す行。skip は、結果の steps のうち、前の質問の lead に出した数
// exploring は、用意した集計に無いので、AI が調べている間（docs/adr/0072-bigquery-fallback.md）
// fresh は、この画面で受け取った答え（過去の会話を開いたものでない）。report は、A3 のレポートの紙を出したか、ガイドの最後の質問で断ったか
export type Exchange = {
  id: number;
  question: string;
  askedAt?: string;
  reply?: ChatResponse;
  exploring?: boolean;
  error?: string;
  guide?: GuideRequest;
  steps?: GuideStep[];
  at?: number;
  lead?: GuideStep[];
  skip?: number;
  fresh?: boolean;
  report?: "open" | "declined";
};

/** A3 のレポートにしない答えの種類。計算方法の説明・調べた答え（ADR-0059）と、行事の発注の期限（ADR-0079）と、売上が動いた理由（ADR-0080）と、切れるおそれの内訳（ADR-0081） */
const NOT_REPORTABLE = ["calculation", "exploration", "event_deadlines", "sales_change", "stockout_risk"];

/** A3 のレポートにできる答え */
export const reportable = ({ reply }: Exchange) =>
  reply?.outcome === "answered" && !!reply.result && !NOT_REPORTABLE.includes(reply.result.kind);


/** A3 のレポートにする答えの選び方（API に送る形。ADR-0059） */
export type AnswerRef = Pick<A3ReportRequest, "answer" | "answer_id">;

/**
 * 答えの選び方。返事の番号（answer_id）があれば、API はそれで選ぶ。失敗した質問を送り直すと、画面の並びと、API に残る順がずれるため。
 * 番号のない古い会話は、結果のある答えを古い順に数えた番号（answer。1 から）で選ぶ（開いた会話の並びは、API に残る順と同じ）
 */
export const answerRef = (exchanges: Exchange[], index: number): AnswerRef => ({
  answer: exchanges.slice(0, index + 1).filter((exchange) => exchange.reply?.result).length,
  answer_id: exchanges[index]?.reply?.answer_id,
});

/** 文章の質問の前に、もう出したガイドの行の数 */
export const shownLines = (exchanges: Exchange[]) => exchanges.reduce((shown, exchange) => Math.max(shown, exchange.at ?? 0), 0);

/** ガイドの結果が出たとき、文章の質問の前の行を、その質問に残す */
export function keepLines(exchanges: Exchange[], said: GuideStep[]): Exchange[] {
  let shown = 0;
  return exchanges.map(({ at, ...exchange }) => {
    if (at === undefined) return exchange;
    const lead = said.slice(shown, at);
    shown = at;
    return { ...exchange, lead };
  });
}
