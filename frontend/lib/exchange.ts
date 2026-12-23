import type { ChatResponse, GuideRequest, GuideStep } from "@/lib/api";

// guide があるのは、ガイドで選んだ質問（送り直すときも、ガイドの条件で送る）。steps があるのは、ガイドの質問と選んだものを会話に出すもの（question は履歴の題で、会話には出さない）
// askedAt は、送った日時（過去の会話は、API が返す値）
// ガイドの途中でした文章の質問は、そこまでのガイドの行の下に出す。at は、前に出ていた行の数（ガイドを続けているあいだ）。
// lead は、結果が出たあとに、その質問の前に残す行。skip は、結果の steps のうち、前の質問の lead に出した数
// fresh は、この画面で受け取った答え（過去の会話を開いたものでない）。report は、A3 のレポートの紙を出したか、ガイドの最後の質問で断ったか
export type Exchange = {
  id: number;
  question: string;
  askedAt?: string;
  reply?: ChatResponse;
  error?: string;
  guide?: GuideRequest;
  steps?: GuideStep[];
  at?: number;
  lead?: GuideStep[];
  skip?: number;
  fresh?: boolean;
  report?: "open" | "declined";
};

/** A3 のレポートにできる答え（結果があり、計算方法の説明でない） */
export const reportable = (exchange: Exchange) =>
  exchange.reply?.outcome === "answered" && !!exchange.reply.result && exchange.reply.result.kind !== "calculation";


/** API に送る答えの番号: 結果のある答えを、会話の古い順に数えた番号（1 から。ADR-0059） */
export const answerNumber = (exchanges: Exchange[], index: number) => exchanges.slice(0, index + 1).filter((exchange) => exchange.reply?.result).length;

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
