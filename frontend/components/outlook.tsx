"use client";

import Link from "next/link";
import type { StockOutlookResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { itemHref } from "@/lib/stock-trend";
import { Definition } from "./report-parts";
import { StaleStock } from "./stale-stock";
import { StoreDataStatus, storeUrl, useStoreData } from "./store-data";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

const UNREADABLE = "欠品の見込みを読めませんでした。少し待って、もう一度開いてください。";

/**
 * 在庫のレポートの「欠品の見込み」（docs/adr/0052-stock-outlook.md）。次の入荷までに在庫が切れそうな商品を、足りない数の多い順に出す。
 * 月とは関係なく、いつも最新の予測を作った日（ふだんは、データの最後の日）の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function OutlookPanel({ storeId }: { storeId?: number }) {
  const state = useStoreData<StockOutlookResult>(storeUrl("/api/inventory/outlook", storeId), UNREADABLE);
  if (state.kind !== "ready") return <StoreDataStatus state={state} />;

  const { as_of, total, rows } = state.result;
  if (rows.length === 0)
    return (
      <>
        <StaleStock days={state.result} />
        <p className="text-[13px] text-body">次の入荷までに切れる見込みの商品は、ありません。</p>
      </>
    );
  return (
    <>
      <StaleStock days={state.result} />
      <p className="mb-2.5 text-[12px] text-muted-foreground">
        {as_of} の在庫と、その先の予測から。全 {total} 件{total > rows.length ? `のうち ${rows.length} 件` : ""}
      </p>
      <Table aria-label="欠品の見込み">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>現在庫（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>次の入荷</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>売れる見込み（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>足りない数（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>切れる日</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={`${row.store_id}-${row.product_id}`}>
              <TableCell>{row.store_name}</TableCell>
              <TableCell>
                <Link href={itemHref(row.store_id, row.product_id)} className="text-primary underline-offset-2 hover:underline">
                  {row.product_name}
                </Link>
              </TableCell>
              <TableCell className={NUM}>{row.stock}</TableCell>
              <TableCell className={NUM}>{dayLabel(row.next_delivery)}</TableCell>
              <TableCell className={NUM}>{row.expected_units.toFixed(1)}</TableCell>
              <TableCell className={NUM}>{row.shortage}</TableCell>
              <TableCell className={NUM}>{dayLabel(row.runs_out_on)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Definition>
        売れる見込み = 最後の日の翌日から、次の入荷の前の日までの、需要予測の合計。足りない数 = 売れる見込み − 現在庫（切り上げ）。切れる日 = 予測を 1 日ずつ引いて、在庫が 0 以下になる最初の日。
      </Definition>
    </>
  );
}
