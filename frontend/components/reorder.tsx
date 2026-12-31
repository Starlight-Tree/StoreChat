"use client";

import Link from "next/link";
import type { StockReorderResult, StockReorderRow } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { itemHref } from "@/lib/stock-trend";
import { Definition } from "./report-parts";
import { StaleStock } from "./stale-stock";
import { StockTrend, TrendLegend } from "./stock-trend";
import { StoreDataStatus, storeUrl, useStoreData } from "./store-data";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const UNREADABLE = "発注点を読めませんでした。少し待って、もう一度開いてください。";

/**
 * 行の状態（docs/adr/0069-stockout-terms.md）。欠品中（現在庫が 0。事実なので確率は付けない）か、在庫が 1 以上の組の欠品リスクの段階。
 * 分け方は API の件数（out_of_stock・high_risk・medium_risk・low_risk）と同じで、重ならない
 */
export type StockState = {
  /** 表の「状態」の列の 1 段目（「欠品中」「高 62%」） */
  label: string;
  /** 列の名前が無い場所の言葉（「欠品中」「欠品リスク 高 62%」） */
  long: string;
  /** 2 段目（「12/3 の入荷まで」「12/2 から」） */
  detail?: string;
  color: string;
  /** 欠品中か（赤の文字にする） */
  out: boolean;
};

/** 列の名前が無い場所で、段階が無い（5% 未満の）組の言葉 */
export const NO_RISK = "欠品リスク 5% 未満";

const TIER = {
  high: { label: "高", color: "var(--destructive)" },
  medium: { label: "中", color: "var(--chart-2)" },
  low: { label: "低", color: "var(--muted-foreground)" },
} as const;

/**
 * 行の状態。欠品リスクは、段階と確率（切り捨ての %。段階の境と食い違わないように）と、おそれが出る日。
 * 5% 未満（段階なし）は undefined（表では「—」、列の名前が無い場所では NO_RISK）
 */
export function stateOf(
  row: Pick<StockReorderRow, "stock" | "stockout_risk" | "risk_tier" | "risk_from" | "next_orderable_delivery">,
): StockState | undefined {
  // 日付は、次回発注の入荷（発注点も欠品リスクも、その前の日まで見る。docs/adr/0066-order-lead-time.md）
  if (row.risk_tier === "out" || row.stock === 0) {
    return { label: "欠品中", long: "欠品中", detail: `${dayLabel(row.next_orderable_delivery)} の入荷まで`, color: "var(--destructive)", out: true };
  }
  // 段階が無い返事（配備の途中で API が古い版のときなど）でも、表を壊さずに「—」にする
  const tier = row.risk_tier === "none" ? undefined : TIER[row.risk_tier];
  if (!tier) return undefined;
  // 0.29 * 100 が 28.999… になるので、わずかに足してから切り捨てる
  const label = `${tier.label} ${Math.floor(row.stockout_risk * 100 + 1e-9)}%`;
  return { label, long: `欠品リスク ${label}`, detail: row.risk_from ? `${dayLabel(row.risk_from)} から` : undefined, color: tier.color, out: false };
}

/**
 * 在庫のレポートの「発注点」（docs/adr/0053-reorder-point.md）。現在庫が発注点以下の商品を、API の順（機会ロスの大きい順）に出す。
 * 月とは関係なく、いつも最新の予測を作った日（ふだんは、データの最後の日）の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function ReorderPanel({ storeId }: { storeId?: number }) {
  const state = useStoreData<StockReorderResult>(storeUrl("/api/inventory/reorder-points", storeId), UNREADABLE);
  if (state.kind !== "ready") return <StoreDataStatus state={state} />;

  const { as_of, total, out_of_stock, high_risk, medium_risk, low_risk, rows } = state.result;
  if (rows.length === 0)
    return (
      <>
        <StaleStock days={state.result} />
        <p className="text-[13px] text-body">発注点を下回る商品は、ありません。</p>
      </>
    );

  // 並びは API の順（機会ロスの大きい順）のまま。件数は、20 件に切る前の全体の数
  return (
    <>
      <StaleStock days={state.result} />
      <p className="mb-1 text-[12px] text-muted-foreground">
        {as_of} の在庫と、その先の予測から。全 {total} 件{total > rows.length ? `のうち ${rows.length} 件` : ""}を、機会ロスの大きい順に
      </p>
      <p className="mb-2.5 text-[13px] text-body">
        <span className="font-semibold text-destructive">欠品中 {out_of_stock} 件</span>
        <span className="mx-2 text-muted-foreground">・</span>
        <span className="font-semibold">
          欠品リスク 高 {high_risk} 件・中 {medium_risk} 件・低 {low_risk} 件
        </span>
        <span className="mx-2 text-muted-foreground">・</span>
        <span>それ以外 {total - out_of_stock - high_risk - medium_risk - low_risk} 件</span>
      </p>
      <TrendLegend historyDays={14} />
      <Table aria-label="発注点">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={HEAD}>状態</TableHead>
            <TableHead className={HEAD}>在庫の推移</TableHead>
            {/* 数の列は、名前と単位を 2 行に分けて幅を詰める（並びの鍵の「機会ロス見込み」まで、横に送らずに見えるように） */}
            <TableHead className={`${HEAD} ${NUM}`}>現在庫<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注済み<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注点<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>不足数<br />（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>機会ロス見込み<br />（円）</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => [row, stateOf(row)] as const).map(([row, status]) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>
                <Link href={itemHref(row.store_id, row.product_id)} className="text-primary underline-offset-2 hover:underline">
                  {row.product_name}
                </Link>
              </TableCell>
              {/* 2 段（1 段目に「欠品中」か段階と確率、2 段目に入荷の日かおそれが出る日）。5% 未満は「—」 */}
              <TableCell className="whitespace-nowrap">
                {status ? (
                  <>
                    <span className={`flex items-center gap-1.5 font-semibold ${status.out ? "text-destructive" : ""}`}>
                      <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
                      {status.label}
                    </span>
                    {status.detail && <span className="mt-0.5 block pl-3.5 text-[12px] text-muted-foreground">{status.detail}</span>}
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
              <TableCell className={NUM}>{formatAmount(row.lost_sales)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Definition>
        発注点 = 次回発注の入荷の前の日までに、多めに売れたときの数（予測の合計に、日ごとの余裕〔多めに売れたときの数 − 予測〕の二乗和の平方根を足す）。現在庫 ＋ 発注済みが、これ以下なら出します。発注済み = もう出してあり、その前に届く数。グラフの赤い線は、その日から数えた発注点で、入荷に向けて下がります。商品の名前を押すと、在庫の推移を大きく見られます。不足数 = 発注点 − 現在庫 − 発注済み（切り上げ）の目安で、発注の数ではありません。機会ロス見込み = 次回発注の入荷の前の日までに足りない数 × 基準価格。切れる日 = 届く日に発注済みを足しながら、現在庫から予測を 1 日ずつ引いて、足りなくなる日。欠品中 = 現在庫が 0。欠品リスク = 在庫が 1 以上の組で、次回発注の入荷の前の日までに、在庫が 0 になる確率（予測と、多めに売れたときの数から）。高は 50% 以上、中は 20% 以上、低は 5% 以上、5% 未満は「—」。日付は、5% 以上になる最初の日。
      </Definition>
    </>
  );
}
