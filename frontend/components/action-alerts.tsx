"use client";

import Link from "next/link";
import type { StockReorderResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { statusOf } from "./reorder";
import { itemHref } from "./stock-trend";

/** 発注点のタブ（レポートの「在庫」の「発注点」）。件数と各行の行き先 */
export const REORDER_TAB = "/reports#stock-reorder";
/** 枠に出す行の数 */
const TOP = 3;

/**
 * 最初の画面の「要対応」（docs/adr/0063-action-alerts.md）。発注点のタブと同じ数と並びを、件数と上位 3 件だけ出す。
 * 件数は発注点のタブへ、各行はその商品の在庫の推移（docs/adr/0065-stock-trend.md）へ移る。店長には担当の店舗だけ（API がしぼる）。発注点以下が 0 件のときと、読めないときは、何も出さない。
 * 発注点は、最初の画面のまとめと同じ 1 回の読み込み（home-briefing.tsx の useHomeData）から受け取る。
 */
export function ActionAlerts({ result, className = "mt-7" }: { result?: StockReorderResult; className?: string }) {
  if (!result || result.total === 0) return null;

  const { as_of, total, out_of_stock, runs_out, rows } = result;
  // ホームの見本 6 回目: 枠のない一覧。見出しの下に赤い線、行は罫線で区切る
  return (
    <section aria-labelledby="action-alerts-title" className={`${className} text-[14px]`}>
      <div className="flex items-baseline justify-between gap-3 border-b-2 border-destructive pb-2.5">
        <h2 id="action-alerts-title" className="text-[17px] font-semibold text-strong">
          要対応
        </h2>
        <span className="text-[13px] text-muted-foreground">{dayLabel(as_of)} の在庫から</span>
      </div>
      <Link
        href={REORDER_TAB}
        aria-label={`発注点の一覧を開く（欠品中 ${out_of_stock} 件・入庫までに切れる ${runs_out} 件・発注点以下 ${total} 件）`}
        className="block border-b border-border py-3 text-body transition-colors hover:bg-muted"
      >
        <span className="block">
          <b className="font-semibold text-destructive">欠品中 {out_of_stock} 件</b>、入庫までに切れる <b className="font-semibold text-strong">{runs_out} 件</b>
        </span>
        <span className="block text-muted-foreground">発注点以下は {total} 件</span>
      </Link>
      <ul>
        {rows.slice(0, TOP).map((row) => {
          const status = statusOf(row, as_of);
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
                  <span className="block text-[13px] whitespace-nowrap" style={{ color: status.color }}>
                    {status.label}
                  </span>
                  <span className="block text-[13px] whitespace-nowrap text-muted-foreground tabular-nums">失う売上 {row.lost_sales.toLocaleString("ja-JP")} 円</span>
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
