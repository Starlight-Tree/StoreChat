"use client";

import { useEffect, useState } from "react";
import type { StockReorderResult, StockReorderRow } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysUntilStockout, StockTrend } from "./stock-trend";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

type State = { kind: "loading" } | { kind: "ready"; result: StockReorderResult } | { kind: "problem"; message: string };

const UNREADABLE = "発注点を読めませんでした。少し待って、もう一度開いてください。";

/** 行の状態（欠品中・入庫までに切れる・入庫までもつ）。分け方は API の件数（out_of_stock・runs_out）と同じ */
type Status = { label: string; detail: string; color: string };

function statusOf(row: StockReorderRow, asOf: string): Status {
  const next = dayLabel(row.next_delivery);
  if (row.stock === 0) return { label: "欠品中", detail: `${next} の入庫まで`, color: "var(--destructive)" };
  if (row.stockout_expected) {
    const days = daysUntilStockout(row.stock, row.forecast_daily ?? []);
    const detail = days === undefined ? `入庫は ${next}` : `${dayLabel(addDays(asOf, days))} に切れる・入庫は ${next}`;
    return { label: "入庫までに切れる", detail, color: "var(--chart-2)" };
  }
  return { label: "入庫までもつ", detail: `${next} の入庫まで`, color: "var(--muted-foreground)" };
}

function Swatch({ kind }: { kind: "actual" | "projected" | "band" | "period" | "stockout" }) {
  if (kind === "band") return <span className="inline-block h-2.5 w-4 rounded-[2px] bg-[color-mix(in_oklab,var(--destructive)_13%,transparent)]" />;
  if (kind === "period") return <span className="inline-block h-2.5 w-4 rounded-[2px] border border-border bg-muted" />;
  if (kind === "stockout") return <span className="inline-block size-2.5 rounded-full bg-destructive" />;
  return (
    <svg width="18" height="8" aria-hidden="true" className="inline-block">
      <line
        x1="1" y1="4" x2="17" y2="4" strokeWidth="2"
        stroke={kind === "actual" ? "var(--chart-1)" : "var(--muted-foreground)"}
        strokeDasharray={kind === "projected" ? "3 3" : undefined}
      />
    </svg>
  );
}

/**
 * 在庫のレポートの「発注点」（docs/adr/0053-reorder-point.md）。今の在庫が発注点以下の商品を、API の順（欠品で失う売上の多い順）に出す。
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

  const { as_of, total, out_of_stock, runs_out, rows } = state.result;
  if (rows.length === 0) return <p className="text-[14px] text-body">発注点を下回る商品は、ありません。</p>;

  // 並びは API の順（欠品で失う売上の多い順）のまま。件数は、20 件に切る前の全体の数
  return (
    <>
      <p className="mb-1 text-[12.5px] text-muted-foreground">
        {as_of} の在庫と、その先の予測から。全 {total} 件{total > rows.length ? `のうち ${rows.length} 件` : ""}を、欠品で失う売上の多い順に
      </p>
      <p className="mb-2.5 text-[14px] text-body">
        <span className="font-semibold text-destructive">欠品中 {out_of_stock} 件</span>
        <span className="mx-2 text-muted-foreground">・</span>
        <span className="font-semibold">入庫までに切れる {runs_out} 件</span>
        <span className="mx-2 text-muted-foreground">・</span>
        <span>入庫までもつ {total - out_of_stock - runs_out} 件</span>
      </p>
      <div className="mb-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-[12.5px] text-muted-foreground">
        <span className="flex items-center gap-1.5"><Swatch kind="actual" />在庫（直近 14 日）</span>
        <span className="flex items-center gap-1.5"><Swatch kind="projected" />予測で引いた在庫</span>
        <span className="flex items-center gap-1.5"><Swatch kind="band" />発注点より下</span>
        <span className="flex items-center gap-1.5"><Swatch kind="period" />次の入庫まで</span>
        <span className="flex items-center gap-1.5"><Swatch kind="stockout" />切れる日</span>
      </div>
      <Table aria-label="発注点">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={HEAD}>状態</TableHead>
            <TableHead className={HEAD}>在庫の推移</TableHead>
            {/* 数の列は、名前と単位を 2 行に分けて幅を詰める（並びの鍵の「失う売上の見込み」まで、横に送らずに見えるように） */}
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注点<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>不足の目安<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>失う売上の見込み<br />（円）</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => [row, statusOf(row, as_of)] as const).map(([row, status]) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>{row.product_name}</TableCell>
              <TableCell className="whitespace-nowrap">
                <span className="flex items-center gap-1.5 font-semibold">
                  <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
                  {status.label}
                </span>
                <span className="mt-0.5 block pl-3.5 text-[12.5px] text-muted-foreground">{status.detail}</span>
              </TableCell>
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
              <TableCell className={NUM}>{row.lost_sales.toLocaleString("ja-JP")}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <p className="mt-3 text-[12.5px] text-muted-foreground">
        発注点 = 次の入庫の前の日までの需要予測の合計 + 安全在庫（1.65 × 直近 56 日の日ごとの販売数の標準偏差 × √その日数）。不足の目安 = 発注点 − 今の在庫（切り上げ）で、発注の数ではありません。失う売上の見込み = 次の入庫の前の日までに足りない数 × 基準価格。切れる日 = 今の在庫から予測を 1 日ずつ引いて、足りなくなる日。
      </p>
    </>
  );
}
