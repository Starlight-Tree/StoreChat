"use client";

import { useEffect, useState } from "react";
import type { StockOutlookResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

type State = { kind: "loading" } | { kind: "ready"; result: StockOutlookResult } | { kind: "problem"; message: string };

const UNREADABLE = "欠品の見込みを読めませんでした。少し待って、もう一度開いてください。";

/**
 * 在庫のレポートの「欠品の見込み」（docs/adr/0052-stock-outlook.md）。次の入庫までに在庫が切れそうな商品を、足りない数の多い順に出す。
 * 月とは関係なく、いつもデータの最後の日の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function OutlookPanel({ storeId }: { storeId?: number }) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    const query = storeId === undefined ? "" : `?store_id=${storeId}`;
    fetch(`/api/inventory/outlook${query}`, { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.status === 401) {
          window.location.replace("/login");
          return;
        }
        if (response.ok) {
          setState({ kind: "ready", result: (await response.json()) as StockOutlookResult });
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
  if (rows.length === 0) return <p className="text-[14px] text-body">次の入庫までに切れる見込みの商品は、ありません。</p>;
  return (
    <>
      <p className="mb-2.5 text-[12.5px] text-muted-foreground">
        {as_of} の在庫と、その先の予測から。全 {total} 件{total > rows.length ? `のうち ${rows.length} 件` : ""}
      </p>
      <Table aria-label="欠品の見込み">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>次の入庫</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>売れる見込み（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>足りない数（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>切れる日</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>{row.product_name}</TableCell>
              <TableCell className={NUM}>{row.stock}</TableCell>
              <TableCell className={NUM}>{dayLabel(row.next_delivery)}</TableCell>
              <TableCell className={NUM}>{row.expected_units.toFixed(1)}</TableCell>
              <TableCell className={NUM}>{row.shortage}</TableCell>
              <TableCell className={NUM}>{dayLabel(row.runs_out_on)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <p className="mt-3 text-[12.5px] text-muted-foreground">
        売れる見込み = 最後の日の翌日から、次の入庫の前の日までの、需要予測の合計。足りない数 = 売れる見込み − 今の在庫（切り上げ）。切れる日 = 予測を 1 日ずつ引いて、在庫が 0 以下になる最初の日。
      </p>
    </>
  );
}
