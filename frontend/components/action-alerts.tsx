"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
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
 * 401 でもログイン画面へは移らない（質問の候補の読み込みと同じ。ログインの切れは、質問を送ったときに分かる。T-82）。
 */
export function ActionAlerts() {
  const [result, setResult] = useState<StockReorderResult>();
  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/inventory/reorder-points", { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.ok) setResult((await response.json()) as StockReorderResult);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);
  if (!result || result.total === 0) return null;

  const { as_of, total, out_of_stock, runs_out, rows } = result;
  return (
    <section aria-labelledby="action-alerts-title" className="mt-7 rounded-xl border border-border bg-card text-[13.5px]">
      <div className="flex items-baseline justify-between gap-3 px-4 pt-3">
        <h2 id="action-alerts-title" className="text-[14px] font-semibold text-strong">
          要対応
        </h2>
        <span className="text-[12px] text-muted-foreground">{dayLabel(as_of)} の在庫から</span>
      </div>
      <Link
        href={REORDER_TAB}
        aria-label={`発注点の一覧を開く（欠品中 ${out_of_stock} 件・入庫までに切れる ${runs_out} 件・発注点以下 ${total} 件）`}
        className="mx-1.5 mt-1 flex flex-wrap items-baseline gap-x-2 rounded-lg px-2.5 py-1.5 text-body transition-colors hover:bg-muted"
      >
        <span className="font-semibold text-destructive">欠品中 {out_of_stock} 件</span>
        <span className="text-muted-foreground">・</span>
        <span className="font-semibold">入庫までに切れる {runs_out} 件</span>
        <span className="text-muted-foreground">・</span>
        <span>発注点以下 {total} 件</span>
      </Link>
      {/* 3 行の列（商品・状態・失う売上）をそろえるため、行は外の格子の列をそのまま使う */}
      <ul className="mx-1.5 mt-0.5 mb-1.5 grid grid-cols-[minmax(0,1fr)_auto_auto] gap-x-4 border-t border-border pt-1">
        {rows.slice(0, TOP).map((row) => {
          const status = statusOf(row, as_of);
          return (
            <li key={`${row.store_id}-${row.product_id}`} className="col-span-3 grid grid-cols-subgrid">
              <Link
                href={itemHref(row.store_id, row.product_id)}
                className="col-span-3 grid grid-cols-subgrid items-baseline rounded-lg px-2.5 py-1.5 transition-colors hover:bg-muted"
              >
                <span className="min-w-0 truncate text-foreground">
                  {row.product_name}
                  <span className="ml-2 text-[12.5px] text-muted-foreground">{row.store_name}</span>
                </span>
                <span className="flex items-center gap-1.5 text-[12.5px] whitespace-nowrap text-body">
                  <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
                  {status.label}
                </span>
                <span className="text-right whitespace-nowrap text-body tabular-nums">
                  <span className="mr-1 text-[12px] text-muted-foreground">失う売上</span>
                  {row.lost_sales.toLocaleString("ja-JP")} 円
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </section>
  );
}
