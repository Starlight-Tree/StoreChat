"use client";

import type { MonthlyReport } from "@/lib/api";
import { formatAmount, formatDecimal, formatPercent } from "@/lib/format";
import { EventPanel } from "./event-deadlines";
import { OutlookPanel } from "./outlook";
import { ReorderPanel } from "./reorder";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";
import { Kpis, Kpi, Definition, Tabs, type Row, breakdown } from "./report-parts";
import { HEAD, NUM } from "./table-classes";

/** 在庫のページ。選んだタブは URL に出す（#stock-reorder など。docs/adr/0063-action-alerts.md） */
export function StockPanel({ report, tab }: { report: MonthlyReport; tab?: string }) {
  const { total, stores, regions } = report;
  return (
    <>
      <Kpis>
        <Kpi id="stock" label="月末の在庫" value={formatAmount(total.month_end_stock)} unit="個" note="月の最後の日の在庫数" />
        <Kpi id="received" label="入荷" value={formatAmount(total.received)} unit="個" note="月の合計" />
        <Kpi id="stockout" label="欠品率" value={formatPercent(total.stockout_rate, 2)} note="商品 × 日のうち" />
        <Kpi id="turnover" label="在庫回転率" value={formatDecimal(total.turnover, 1)} unit="回" note="月の販売数 ÷ 平均在庫" />
      </Kpis>
      <Tabs
        key={tab}
        label="在庫の内訳"
        initial={tab}
        onSelect={(id) => history.replaceState(null, "", `#stock-${id}`)}
        tabs={[
          ...breakdown(regions, stores, (head, rows) => <StockTable label={`${head}別の在庫`} head={head} rows={rows} />),
          // 欠品の見込みは、月と関係なく、最新の予測を作った日の時点。店舗を選んでいれば、その店舗だけ（docs/adr/0052-stock-outlook.md）
          { id: "outlook", name: "欠品の見込み", content: <OutlookPanel storeId={report.scope?.store_id} /> },
          // 発注点も、同じ時点・同じ店舗の絞り込み（docs/adr/0053-reorder-point.md）
          { id: "reorder", name: "発注点", content: <ReorderPanel storeId={report.scope?.store_id} /> },
          // 行事の発注の期限も、同じ時点・同じ店舗の絞り込み（docs/adr/0079-event-order-deadline.md）
          { id: "event", name: "行事", content: <EventPanel storeId={report.scope?.store_id} /> },
        ]}
      />
    </>
  );
}

function StockTable({ label, head, rows }: { label: string; head: string; rows: Row[] }) {
  return (
    <>
      <Table aria-label={label}>
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>{head}</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>月末の在庫（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>入荷（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>販売数（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>欠品率</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>在庫回転率（回）</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={row.id}>
              <TableCell>{row.name}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.month_end_stock)}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.received)}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.units)}</TableCell>
              <TableCell className={NUM}>{formatPercent(row.figures.stockout_rate, 2)}</TableCell>
              <TableCell className={NUM}>{formatDecimal(row.figures.turnover, 1)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Definition>欠品率 = 欠品した「商品 × 日」÷ 全部の「商品 × 日」。在庫回転率 = 月の販売数 ÷ 1 日あたりの平均在庫数。</Definition>
    </>
  );
}
