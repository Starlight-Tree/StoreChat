"use client";

import { useEffect, useState } from "react";
import type { HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatGrowth, reportMonthLabel } from "@/lib/format";
import { reportQuestion } from "@/lib/report-summary";

/**
 * 最初の画面の「まとめ」（docs/adr/0068-home-briefing.md。ロードマップ 5-35）。
 * 題（だれの・いつまでのデータか）→ 質問の欄（chat.tsx）→ 今日のまとめ → 追っている指標 → くわしく見る。広い画面では、右に要対応（chat.tsx）。
 * 店長には担当の店舗だけ（API がしぼる）。月の集計が読めないときは、まとめと指標を出さない。
 */

/** 最初の画面が読む数。月の集計と発注点を、開くたびに 1 回ずつ読む（発注点は、要対応と共用） */
export type HomeData = { loaded: boolean; report?: MonthlyReport; reorder?: StockReorderResult };

async function read<T>(url: string, signal: AbortSignal): Promise<T | undefined> {
  try {
    const response = await fetch(url, { cache: "no-store", signal });
    return response.ok ? ((await response.json()) as T) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * active になったときに、月の集計と発注点を読む。読めないもの（401 も）は undefined のまま。
 * 401 でもログイン画面へは移らない（質問の候補の読み込みと同じ。ログインの切れは、質問を送ったときに分かる。T-82）。
 */
export function useHomeData(active: boolean): HomeData {
  const [data, setData] = useState<HomeData>({ loaded: false });
  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    void Promise.all([
      read<MonthlyReport>("/api/reports/monthly", controller.signal),
      read<StockReorderResult>("/api/inventory/reorder-points", controller.signal),
    ]).then(([report, reorder]) => {
      if (!controller.signal.aborted) setData({ loaded: true, report, reorder });
    });
    return () => controller.abort();
  }, [active]);
  return data;
}

/** 空の画面の題。だれの・いつまでのデータか。月の集計が読めないときは「まとめ」だけ */
export function HomeTitle({ data }: { data: HomeData }) {
  const { loaded, report, reorder } = data;
  const title = report ? `${report.scope ? report.scope.store_name : "全店舗"}のまとめ` : "まとめ";
  return (
    <div className="mb-4 flex items-baseline gap-4 px-1">
      <h1 className="text-[19px] leading-[1.5] font-semibold text-strong">{loaded ? title : "\u00a0"}</h1>
      {reorder && <span className="text-[13px] text-muted-foreground">{dayLabel(reorder.as_of)} までのデータ</span>}
    </div>
  );
}

/** 覚えていない人の指標（API と同じ初めの 4 つ） */
const DEFAULT_METRICS: HomeMetric[] = ["sales", "customers", "spend", "risk"];
/** 前年比が、この幅以上動いたら「変わった」とみなす（ADR-0068。置いた値で、出典はない） */
const MOVED = 0.02;
/** まとめの文の行の上限（Shopify のホームの気づきと同じく 3 件まで） */
const MAX_LINES = 3;

/** その人の追っている指標を読む。読めないときは、初めの 4 つ */
function useTracked(): HomeMetric[] | undefined {
  const [tracked, setTracked] = useState<HomeMetric[]>();
  useEffect(() => {
    const controller = new AbortController();
    void read<{ metrics: HomeMetric[] }>("/api/home-metrics", controller.signal).then((found) => {
      if (!controller.signal.aborted) setTracked(found?.metrics ?? DEFAULT_METRICS);
    });
    return () => controller.abort();
  }, []);
  return tracked;
}

/** 「12.0% 少ない」の形 */
function moved(ratio: number): string {
  const text = formatGrowth(ratio);
  return `${text.slice(1)} ${text.startsWith("+") ? "多い" : "少ない"}`;
}

type Line = { key: string; text: string; ask: string };

/** 追っている指標で、変わったことだけを、決まった型の文にする。売上が動いたときは、客数と客単価のどちらが動いたかを添え、客数・客単価の行は出さない */
function digestLines(report: MonthlyReport, tracked: HomeMetric[]): Line[] {
  const { total } = report;
  const movedBy = (ratio?: number) => (ratio !== undefined && Math.abs(ratio - 1) >= MOVED ? ratio : undefined);
  const ask = reportQuestion("sales", report);
  const lines: Line[] = [];
  const sales = tracked.includes("sales") ? movedBy(total.sales_yoy) : undefined;
  if (sales !== undefined) {
    const customers = movedBy(total.customers_yoy);
    const spend = movedBy(total.spend_yoy);
    const why = [
      customers === undefined ? undefined : `客数が${customers > 1 ? "増えた" : "減った"}`,
      spend === undefined ? undefined : `客単価が${spend > 1 ? "上がった" : "下がった"}`,
    ].filter(Boolean);
    lines.push({ key: "sales", text: `売上が前の年より ${moved(sales)}。${why.length ? `${why.join("・")}。` : ""}`, ask });
  } else {
    for (const [id, subject, ratio] of [["customers", "客数", total.customers_yoy], ["spend", "客単価", total.spend_yoy]] as const) {
      const found = tracked.includes(id) ? movedBy(ratio) : undefined;
      if (found !== undefined) lines.push({ key: id, text: `${subject}が前の年より ${moved(found)}。`, ask });
    }
  }
  return lines.slice(0, MAX_LINES);
}

/** 質問の欄の下の、今日のまとめ。月の集計が読めないときは出さない。文の「なぜ？」は、その条件の質問を入力欄に入れる（送らない） */
export function HomeBriefing({ data, onAsk }: { data: HomeData; onAsk: (question: string) => void }) {
  const tracked = useTracked();
  const { report } = data;
  if (!report || !tracked) return null;
  const month = reportMonthLabel(report.month).replace(/^\d+ 年 /, "");
  const lines = digestLines(report, tracked);
  return (
    <div className="text-[14px]">
      <section aria-labelledby="digest-title" className="mt-9 px-1">
        <h2 id="digest-title" className="text-[13px] font-medium text-muted-foreground">
          今日のまとめ（追っている指標で、変わったことだけ）
        </h2>
        <ul className="mt-2.5 flex flex-col gap-3.5">
          {lines.length === 0 && <li className="text-[22px] leading-[1.45] font-medium text-strong">大きく変わった指標は、ありません。</li>}
          {lines.map((line) => (
            <li key={line.key} className="flex items-center gap-5">
              <span className="min-w-0 flex-1 text-[26px] leading-[1.45] font-medium text-strong">{line.text}</span>
              <button
                type="button"
                onClick={() => onAsk(line.ask)}
                className="flex min-h-10 shrink-0 items-center rounded-full border border-primary px-[18px] text-[14px] font-medium text-primary hover:bg-primary/10"
              >
                なぜ？
              </button>
            </li>
          ))}
        </ul>
        <p className="mt-2.5 text-[13px] text-muted-foreground">
          {month} の数を、前の年の {month} と比べています。
        </p>
      </section>
    </div>
  );
}
