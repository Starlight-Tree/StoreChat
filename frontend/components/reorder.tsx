"use client";

import Link from "next/link";
import type { StockReorderResult, StockReorderRow } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { addDays, daysUntilStockout, itemHref, StockTrend, TrendLegend } from "./stock-trend";
import { StoreDataStatus, useStoreData } from "./store-data";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const UNREADABLE = "発注点を読めませんでした。少し待って、もう一度開いてください。";

/** 行の状態（欠品中・入庫までに切れる・入庫までもつ）。分け方は API の件数（out_of_stock・runs_out）と同じ */
type Status = { label: string; detail: string; color: string };

export function statusOf(
  row: Pick<StockReorderRow, "stock" | "stockout_expected" | "forecast_daily" | "arrivals_daily" | "next_orderable_delivery">,
  asOf: string,
): Status {
  // 日付は、次に発注できる入庫（発注点も欠品の見込みも、その前の日まで見る。docs/adr/0066-order-lead-time.md）
  const next = dayLabel(row.next_orderable_delivery);
  if (row.stock === 0) return { label: "欠品中", detail: `${next} の入庫まで`, color: "var(--destructive)" };
  if (row.stockout_expected) {
    const days = daysUntilStockout(row.stock, row.forecast_daily ?? [], row.arrivals_daily ?? []);
    const detail = days === undefined ? `入庫は ${next}` : `${dayLabel(addDays(asOf, days))} に切れる・入庫は ${next}`;
    return { label: "入庫までに切れる", detail, color: "var(--chart-2)" };
  }
  return { label: "入庫までもつ", detail: `${next} の入庫まで`, color: "var(--muted-foreground)" };
}

const TIER = {
  high: { label: "高", color: "var(--destructive)" },
  medium: { label: "中", color: "var(--chart-2)" },
  low: { label: "低", color: "var(--muted-foreground)" },
} as const;

/**
 * 欠品のリスク（docs/adr/0067-stockout-risk.md）。段階と確率（切り捨ての %。段階の境と食い違わないように）と、おそれが出る日。
 * 5% 未満（段階なし）は出さないので undefined
 */
export function riskOf(row: Pick<StockReorderRow, "stockout_risk" | "risk_tier" | "risk_from">) {
  // 段階が無い返事（配備の途中で API が古い版のときなど）でも、表を壊さずに「—」にする
  const tier = row.risk_tier === "none" ? undefined : TIER[row.risk_tier];
  if (!tier) return undefined;
  // 0.29 * 100 が 28.999… になるので、わずかに足してから切り捨てる
  const percent = Math.floor(row.stockout_risk * 100 + 1e-9);
  return { label: `${tier.label} ${percent}%`, from: row.risk_from ? `${dayLabel(row.risk_from)} から` : undefined, color: tier.color };
}

/**
 * 在庫のレポートの「発注点」（docs/adr/0053-reorder-point.md）。今の在庫が発注点以下の商品を、API の順（欠品で失う売上の多い順）に出す。
 * 月とは関係なく、いつもデータの最後の日の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function ReorderPanel({ storeId }: { storeId?: number }) {
  const state = useStoreData<StockReorderResult>("/api/inventory/reorder-points", storeId, UNREADABLE);
  if (state.kind !== "ready") return <StoreDataStatus state={state} />;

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
      <TrendLegend historyDays={14} />
      <Table aria-label="発注点">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={HEAD}>状態</TableHead>
            <TableHead className={HEAD}>欠品のリスク</TableHead>
            <TableHead className={HEAD}>在庫の推移</TableHead>
            {/* 数の列は、名前と単位を 2 行に分けて幅を詰める（並びの鍵の「失う売上の見込み」まで、横に送らずに見えるように） */}
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注済み<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注点<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>不足の目安<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>失う売上の見込み<br />（円）</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => [row, statusOf(row, as_of), riskOf(row)] as const).map(([row, status, risk]) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>
                <Link href={itemHref(row.store_id, row.product_id)} className="text-primary underline-offset-2 hover:underline">
                  {row.product_name}
                </Link>
              </TableCell>
              <TableCell className="whitespace-nowrap">
                <span className="flex items-center gap-1.5 font-semibold">
                  <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
                  {status.label}
                </span>
                <span className="mt-0.5 block pl-3.5 text-[12.5px] text-muted-foreground">{status.detail}</span>
              </TableCell>
              {/* 状態の列と同じ 2 段（1 段目に段階と確率、2 段目におそれが出る日） */}
              <TableCell className="whitespace-nowrap">
                {risk ? (
                  <>
                    <span className="flex items-center gap-1.5 font-semibold">
                      <span className="inline-block size-2 rounded-full" style={{ background: risk.color }} />
                      {risk.label}
                    </span>
                    {risk.from && <span className="mt-0.5 block pl-3.5 text-[12.5px] text-muted-foreground">{risk.from}</span>}
                  </>
                ) : (
                  <span className="text-muted-foreground">—</span>
                )}
              </TableCell>
              <TableCell>
                <StockTrend
                  name={`${row.store_name}の${row.product_name}`}
                  asOf={as_of}
                  until={row.next_orderable_delivery}
                  stock={row.stock}
                  onOrder={row.on_order}
                  reorderPoint={row.reorder_point}
                  history={row.stock_history ?? []}
                  forecast={row.forecast_daily ?? []}
                  arrivals={row.arrivals_daily ?? []}
                  reorderPoints={row.reorder_point_daily ?? []}
                />
              </TableCell>
              <TableCell className={NUM}>{row.stock}</TableCell>
              <TableCell className={NUM}>{row.on_order}</TableCell>
              <TableCell className={NUM}>{row.reorder_point.toFixed(1)}</TableCell>
              <TableCell className={NUM}>{row.shortfall}</TableCell>
              <TableCell className={NUM}>{row.lost_sales.toLocaleString("ja-JP")}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <p className="mt-3 text-[12.5px] text-muted-foreground">
        発注点 = 次に発注できる入庫の前の日までに、多めに売れたときの数（予測の合計に、日ごとの余裕〔多めに売れたときの数 − 予測〕の二乗和の平方根を足す）。今の在庫 ＋ 発注済みが、これ以下なら出します。発注済み = もう出してあり、その前に届く数。グラフの赤い線は、その日から数えた発注点で、入庫に向けて下がります。商品の名前を押すと、在庫の推移を大きく見られます。不足の目安 = 発注点 − 今の在庫 − 発注済み（切り上げ）で、発注の数ではありません。失う売上の見込み = 次に発注できる入庫の前の日までに足りない数 × 基準価格。切れる日 = 届く日に発注済みを足しながら、今の在庫から予測を 1 日ずつ引いて、足りなくなる日。欠品のリスク = 次に発注できる入庫の前の日までに、在庫が 0 になる確率（予測と、多めに売れたときの数から）。高は 50% 以上、中は 20% 以上、低は 5% 以上、5% 未満は「—」。日付は、5% 以上になる最初の日。
      </p>
    </>
  );
}
