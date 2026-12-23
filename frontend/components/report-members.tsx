"use client";

import type { MonthlyReport } from "@/lib/api";
import { formatAmount, formatPercent, formatRounded } from "@/lib/format";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";
import { Kpis, Kpi, Definition, Tabs, type Row, breakdown } from "./report-parts";
import { HEAD, NUM } from "./table-classes";

export function MembersPanel({ report }: { report: MonthlyReport }) {
  const { total, stores, regions } = report;
  return (
    <>
      <Kpis>
        <Kpi id="visits" label="会員の来店" value={formatAmount(total.visits)} unit="回" note="店舗ごとの合計" />
        <Kpi id="members" label="来店した会員" value={formatAmount(total.visiting_members)} unit="人" note="店舗ごとの人数の合計" />
        <Kpi id="repeat" label="リピート率" value={formatPercent(total.repeat_rate)} note="月に 2 回以上来た会員" />
        <Kpi id="per-visit" label="1 回あたりの購入額" value={formatRounded(total.amount_per_visit)} unit="円" note="会員の購入額 ÷ 来店回数" />
      </Kpis>
      <Tabs label="会員の来店の内訳" tabs={breakdown(regions, stores, (head, rows) => <MembersTable label={`${head}別の会員の来店`} head={head} rows={rows} />)} />
    </>
  );
}

function MembersTable({ label, head, rows }: { label: string; head: string; rows: Row[] }) {
  return (
    <>
      <Table aria-label={label}>
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>{head}</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>来店（回）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>来店した会員（人）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>リピート率</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>1 回あたりの購入額（円）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>会員の売上の割合</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={row.id}>
              <TableCell>{row.name}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.visits)}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.visiting_members)}</TableCell>
              <TableCell className={NUM}>{formatPercent(row.figures.repeat_rate)}</TableCell>
              <TableCell className={NUM}>{formatRounded(row.figures.amount_per_visit)}</TableCell>
              <TableCell className={NUM}>{formatPercent(row.figures.member_share)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Definition>リピート率 = その月に 2 回以上来た会員 ÷ その月に来た会員。会員の売上の割合 = 会員の購入額 ÷ 店舗の売上。</Definition>
    </>
  );
}
