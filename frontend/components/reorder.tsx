"use client";

import { useEffect, useState } from "react";
import type { StockReorderResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { StockTrend } from "./stock-trend";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

type State = { kind: "loading" } | { kind: "ready"; result: StockReorderResult } | { kind: "problem"; message: string };

const UNREADABLE = "発注点を読めませんでした。少し待って、もう一度開いてください。";

/**
 * 在庫のレポートの「発注点」（docs/adr/0053-reorder-point.md）。今の在庫が発注点以下の商品を、不足の目安の多い順に出す。
 * 月とは関係なく、いつもデータの最後の日の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function ReorderPanel({ storeId }: { storeId?: number }) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    const query = storeId === undefined ? "" : `?store_id=${storeId}`;
    fetch(`/api/inventory/reorder-points${query}`, { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.status === 401) {
          window.location.replace("/login");
          return;
        }
        if (response.ok) {
          setState({ kind: "ready", result: (await response.json()) as StockReorderResult });
          return;
        }
        const body = (await response.json().catch(() => undefined)) as { message?: string } | undefined;
        setState({ kind: "problem", message: response.status === 404 && body?.message ? body.message : UNREADABLE });
      })
      .catch(() => {
        if (!controller.signal.aborted) setState({ kind: "problem", message: UNREADABLE });
      });
    return () => controller.abort();
  }, [storeId]);

  if (state.kind === "loading") return <p className="text-[14px] text-muted-foreground">読み込み中…</p>;
  if (state.kind === "problem") return <p className="text-[14px] text-body">{state.message}</p>;

  const { as_of, total, rows } = state.result;
  if (rows.length === 0) return <p className="text-[14px] text-body">発注点を下回る商品は、ありません。</p>;
  return (
    <>
      <p className="mb-2.5 text-[12.5px] text-muted-foreground">
        {as_of} の在庫と、その先の予測から。全 {total} 件{total > rows.length ? `のうち ${rows.length} 件` : ""}
      </p>
      <div className="mb-2 flex flex-wrap gap-x-5 gap-y-1 text-[12.5px] text-muted-foreground">
        <span>実線: 直近 14 日の在庫</span>
        <span>点線: 次の入庫の前の日までの、予測で引いた在庫</span>
        <span>破線: 発注点</span>
        <span>縦線: 次の入庫の日</span>
      </div>
      <Table aria-label="発注点">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={HEAD}>在庫の推移</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注点（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>不足の目安（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>次の入庫</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>欠品の見込み</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>{row.product_name}</TableCell>
              <TableCell>
                <StockTrend
                  name={`${row.store_name}の${row.product_name}`}
                  asOf={as_of}
                  nextDelivery={row.next_delivery}
                  stock={row.stock}
                  reorderPoint={row.reorder_point}
                  history={row.stock_history ?? []}
                  forecast={row.forecast_daily ?? []}
                />
              </TableCell>
              <TableCell className={NUM}>{row.stock}</TableCell>
              <TableCell className={NUM}>{row.reorder_point.toFixed(1)}</TableCell>
              <TableCell className={NUM}>{row.shortfall}</TableCell>
              <TableCell className={NUM}>{dayLabel(row.next_delivery)}</TableCell>
              <TableCell className={NUM}>{row.stockout_expected ? "あり" : "—"}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <p className="mt-3 text-[12.5px] text-muted-foreground">
        発注点 = 次の入庫の前の日までの需要予測の合計 + 安全在庫（1.65 × 直近 56 日の日ごとの販売数の標準偏差 × √その日数）。不足の目安 = 発注点 − 今の在庫（切り上げ）で、発注の数ではありません。欠品の見込み = 需要予測の合計が今の在庫より多い。
      </p>
    </>
  );
}
