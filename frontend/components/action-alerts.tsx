"use client";

import Link from "next/link";
import type { EventDeadlineResult, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { REORDER_TAB } from "@/lib/stockout-risk";
import { EventAlerts } from "./event-deadlines";
import { StaleStock } from "./stale-stock";
import { itemHref } from "./stock-trend";

/**
 * 最初の画面の「要対応」（docs/adr/0063-action-alerts.md）。発注点のタブと同じ数と並びを、件数と、欠品中の上位 3 件だけ出す。
 * 件数は発注点のタブへ、各行はその商品の在庫の推移（docs/adr/0065-stock-trend.md）へ移る。店長には担当の店舗だけ（API がしぼる）。
 * 下に、行事の発注の期限（docs/adr/0079-event-order-deadline.md）を続ける。無いほうと読めないほうは出さず、どちらも無ければ、置く側（home-briefing.tsx の HomePanels）が枠ごと出さない。
 * 発注点と行事は、最初の画面のまとめと同じ 1 回の読み込み（home-briefing.tsx の useHomeData）から受け取る。
 */
export function ActionAlerts({ asOf, reorder, events }: { asOf: string; reorder?: StockReorderResult; events?: EventDeadlineResult }) {
  const days = reorder ?? events;
  // 見出しと行は、罫線で区切る。枠は置く側が付ける
  return (
    <section aria-labelledby="action-alerts-title" className="text-[13px]">
      <div className="flex items-baseline justify-between gap-3 border-b border-border pb-2.5">
        <h2 id="action-alerts-title" className="text-[15.5px] font-semibold text-strong">
          要対応
        </h2>
        <span className="text-[12px] text-muted-foreground">{dayLabel(asOf)} の在庫から</span>
      </div>
      {days && <StaleStock days={days} className="border-b border-border py-2.5" />}
      {reorder && <ReorderAlerts result={reorder} />}
      {events && <EventAlerts rows={events.rows} />}
    </section>
  );
}

/** 欠品中と、発注点以下の件数。欠品中の組は、機会ロスの大きい 3 件を名指しする（docs/adr/0082-home-priority-items.md）。これから切れる商品は、まとめの在庫の行に出る */
function ReorderAlerts({ result }: { result: StockReorderResult }) {
  const { total, out_of_stock, top_out } = result;
  const out = out_of_stock > 0 ? `欠品中 ${out_of_stock} 件` : undefined;
  return (
    <>
      {/* 読み上げの名前は、見えている文字で始める（WCAG 2.5.3） */}
      <Link
        href={REORDER_TAB}
        aria-label={`${out ? `${out} ` : ""}発注点以下は ${total} 件。発注点の一覧を開く`}
        className="block border-b border-border py-3 text-body transition-colors hover:bg-muted"
      >
        {out && <b className="block font-semibold text-destructive">{out}</b>}
        <span className="block text-muted-foreground">発注点以下は {total} 件</span>
      </Link>
      {top_out.length > 0 && (
        <ul>
          {top_out.map((row) => (
            <li key={`${row.store_id}-${row.product_id}`}>
              <Link
                href={itemHref(row.store_id, row.product_id)}
                className="flex justify-between gap-3 border-b border-border py-3 transition-colors hover:bg-muted"
              >
                <span className="min-w-0">
                  <span className="block truncate text-foreground">{row.product_name}</span>
                  <span className="block text-[12px] text-muted-foreground">{row.store_name}</span>
                </span>
                <span className="text-right">
                  <b className="block font-semibold whitespace-nowrap text-destructive">欠品中</b>
                  <span className="block text-[12px] whitespace-nowrap text-muted-foreground tabular-nums">機会ロス {formatAmount(row.lost_sales)} 円</span>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
