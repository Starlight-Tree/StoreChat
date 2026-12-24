"use client";

import { useEffect, useState } from "react";
import type { MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";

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
