"use client";

import Link from "next/link";
import type { EventDeadlineResult, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { EventAlerts } from "./event-deadlines";
import { NO_RISK, stateOf } from "./reorder";
import { itemHref } from "./stock-trend";

/** 発注点のタブ（レポートの「在庫」の「発注点」）。件数と各行の行き先 */
export const REORDER_TAB = "/reports#stock-reorder";
/** 枠に出す行の数 */
const TOP = 3;

/**
 * 最初の画面の「要対応」（docs/adr/0063-action-alerts.md）。発注点のタブと同じ数と並びを、件数と上位 3 件だけ出す。
 * 件数は発注点のタブへ、各行はその商品の在庫の推移（docs/adr/0065-stock-trend.md）へ移る。店長には担当の店舗だけ（API がしぼる）。
 * 下に、行事の発注の期限（docs/adr/0079-event-order-deadline.md）を続ける。無いほうと読めないほうは出さず、どちらも無ければ、置く側（home-briefing.tsx の HomePanels）が枠ごと出さない。
 * 発注点と行事は、最初の画面のまとめと同じ 1 回の読み込み（home-briefing.tsx の useHomeData）から受け取る。
 */
export function ActionAlerts({ asOf, reorder, events }: { asOf: string; reorder?: StockReorderResult; events?: EventDeadlineResult }) {
  // 見出しの下に赤い線、行は罫線で区切る。枠は置く側が付ける
  return (
    <section aria-labelledby="action-alerts-title" className="text-[14px]">
      <div className="flex items-baseline justify-between gap-3 border-b-2 border-destructive pb-2.5">
        <h2 id="action-alerts-title" className="text-[17px] font-semibold text-strong">
          要対応
        </h2>
        <span className="text-[13px] text-muted-foreground">{dayLabel(asOf)} の在庫から</span>
      </div>
      {reorder && <ReorderAlerts result={reorder} />}
      {events && <EventAlerts rows={events.rows} />}
    </section>
  );
}

/** 発注点以下の件数と、失う売上の多い 3 件 */
function ReorderAlerts({ result }: { result: StockReorderResult }) {
  const { total, out_of_stock, high_risk, rows } = result;
  return (
    <>
      {/* 読み上げの名前は、見えている文字で始める（WCAG 2.5.3） */}
      <Link
        href={REORDER_TAB}
        aria-label={`欠品中 ${out_of_stock} 件、切れるおそれが高い ${high_risk} 件 発注点以下は ${total} 件。発注点の一覧を開く`}
        className="block border-b border-border py-3 text-body transition-colors hover:bg-muted"
      >
        <span className="block">
          {/* 欠品中（在庫 0）と、在庫が 1 以上の組の切れるおそれ 高は重ならない（docs/adr/0069-stockout-terms.md） */}
          <b className="font-semibold text-destructive">欠品中 {out_of_stock} 件</b>、切れるおそれが高い <b className="font-semibold text-strong">{high_risk} 件</b>
        </span>
        <span className="block text-muted-foreground">発注点以下は {total} 件</span>
      </Link>
      <ul>
        {rows.slice(0, TOP).map((row) => {
          // 状態は、在庫の推移のページと同じ言葉（列の名前が無いので「切れるおそれ」を前に付ける）
          const status = stateOf(row);
          return (
            <li key={`${row.store_id}-${row.product_id}`}>
              <Link
                href={itemHref(row.store_id, row.product_id)}
                className="flex justify-between gap-3 border-b border-border py-3 transition-colors hover:bg-muted"
              >
                <span className="min-w-0">
                  <span className="block truncate text-foreground">{row.product_name}</span>
                  <span className="block text-[13px] text-muted-foreground">{row.store_name}</span>
                </span>
                <span className="text-right">
                  <span className="block text-[13px] whitespace-nowrap" style={{ color: status?.color ?? "var(--muted-foreground)" }}>
                    {status?.long ?? NO_RISK}
                  </span>
                  <span className="block text-[13px] whitespace-nowrap text-muted-foreground tabular-nums">失う売上 {formatAmount(row.lost_sales)} 円</span>
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </>
  );
}
