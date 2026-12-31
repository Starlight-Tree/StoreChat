"use client";

import { useState } from "react";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import type { MonthlyReport } from "@/lib/api";
import { axisFor, formatAmount, formatPercent, formatRounded, fullPeriodLabel, partialDay } from "@/lib/format";
import { lastYearName } from "@/lib/report-summary";
import { NamedBar } from "./named-bar";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";
import { type Figures, KEY, KPI_ROW, KPI_ITEM, type KpiText, KpiBody, Growth, Definition, Tabs, type Row, breakdown } from "./report-parts";
import { HEAD, NUM } from "./table-classes";
import { AXIS, CHART, type Metric, METRICS, TrendChart } from "./trend-chart";

export function SalesPanel({ report }: { report: MonthlyReport }) {
  const { total, stores, regions } = report;
  const [metric, setMetric] = useState<Metric>(METRICS[0]);
  const month = fullPeriodLabel(report.period);
  const through = partialDay(report.period);
  const compared = through === undefined ? "前年の同じ月" : `${lastYearName(report)}（${fullPeriodLabel(report.compare_period)}）`;
  const text: Record<Metric["id"], KpiText> = {
    sales: { label: "売上", value: formatAmount(total.sales), unit: "円", note: <>前年比 <Growth ratio={total.sales_yoy} /></> },
    customers: { label: "客数", value: formatAmount(total.customers), unit: "人", note: <>前年比 <Growth ratio={total.customers_yoy} /></> },
    spend: { label: "客単価", value: formatRounded(total.spend), unit: "円", note: <>前年比 <Growth ratio={total.spend_yoy} /></> },
  };
  return (
    <>
      {/* 数は、下のグラフの切り替えを兼ねる。選んだ数の下に線を引く */}
      <div className="@container">
        <div role="group" aria-label="グラフに出す指標" className={KPI_ROW}>
          {METRICS.map((item) => (
            <button
              key={item.id}
              type="button"
              data-kpi={item.id}
              aria-pressed={metric.id === item.id}
              className={`${KPI_ITEM} cursor-pointer border-x-0 border-t-0 bg-transparent px-0 pt-0 text-left aria-pressed:border-primary aria-[pressed=false]:hover:border-input`}
              onClick={() => setMetric(item)}
            >
              <KpiBody {...text[item.id]} />
            </button>
          ))}
        </div>
      </div>
      <div className="mt-4">
        <TrendChart points={report.trend} metric={metric} through={through} />
      </div>
      <div className="mt-2">
        <Tabs
          label="売上の内訳"
          tabs={[
            ...breakdown(regions, stores, (head, rows) => <SalesTable label={`${head}別の売上`} head={head} rows={rows} total={total} compared={compared} />),
            {
              id: "hours",
              name: "時間帯別",
              caption: `${month}の売上の合計（円）`,
              content: report.hours.length > 0 ? <HoursChart hours={report.hours} /> : <p className="text-[13px] text-muted-foreground">この月の時間帯別の売上は、まだありません。</p>,
            },
          ]}
        />
      </div>
    </>
  );
}

/** 売上・客数・客単価の表（地域別・店舗別）。行が 2 つ以上のときは、最後に合計を出す。compared は、前年比で比べた相手 */
function SalesTable({ label, head, rows, total, compared }: { label: string; head: string; rows: Row[]; total: Figures; compared: string }) {
  return (
    <>
      <Table aria-label={label}>
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>{head}</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>売上（円）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>前年比</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>客数（人）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>客単価（円）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>割合</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((row) => (
            <TableRow key={row.id}>
              <TableCell>{row.name}</TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.sales)}</TableCell>
              <TableCell className={NUM}><Growth ratio={row.figures.sales_yoy} /></TableCell>
              <TableCell className={NUM}>{formatAmount(row.figures.customers)}</TableCell>
              <TableCell className={NUM}>{formatRounded(row.figures.spend)}</TableCell>
              <TableCell className={NUM}>{formatPercent(row.share)}</TableCell>
            </TableRow>
          ))}
          {rows.length > 1 && (
            <TableRow className="font-bold">
              <TableCell>合計</TableCell>
              <TableCell className={NUM}>{formatAmount(total.sales)}</TableCell>
              <TableCell className={NUM}><Growth ratio={total.sales_yoy} /></TableCell>
              <TableCell className={NUM}>{formatAmount(total.customers)}</TableCell>
              <TableCell className={NUM}>{formatRounded(total.spend)}</TableCell>
              <TableCell className={NUM}>{formatPercent(total.sales ? 1 : undefined)}</TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      <Definition>客単価 = 売上 ÷ 客数。前年比 = {compared}との比。</Definition>
    </>
  );
}

/** 時間帯別の売上。1 つの系列の、時間ごとの合計なので、棒（0 から） */
function HoursChart({ hours }: { hours: MonthlyReport["hours"] }) {
  const data = hours.map((hour) => {
    const label = `${hour.hour}時`;
    return { label, now: hour.sales, bar: `${label} ${formatAmount(hour.sales)}円` };
  });
  const config: ChartConfig = { now: { label: "売上", color: "var(--chart-1)" } };
  const axis = axisFor(Math.max(...data.map((point) => point.now)));
  return (
    <div role="img" aria-label="時間帯別の売上の棒グラフ">
      <div className="mb-1.5 flex gap-4 text-[12px] text-body">
        <span className={`${KEY} before:bg-chart-1`}>売上</span>
        <span className="ml-auto text-muted-foreground">単位: {axis.unitName}</span>
      </div>
      <ChartContainer config={config} className={`${CHART} ${AXIS}`}>
        <BarChart data={data} accessibilityLayer={false} margin={{ top: 8, right: 0, bottom: 0, left: 0 }} barCategoryGap="12%">
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" interval={0} height={24} tickLine={false} axisLine={{ stroke: "var(--input)" }} />
          <YAxis width={48} domain={[0, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / axis.unit)} />
          <ChartTooltip
            cursor={{ fill: "var(--tag)" }}
            isAnimationActive={false}
            content={<ChartTooltipContent formatter={(value) => <span>売上: {formatAmount(Number(value))}円</span>} />}
          />
          <Bar dataKey="now" fill="var(--color-now)" maxBarSize={22} radius={[3, 3, 0, 0]} isAnimationActive={false} shape={NamedBar} />
        </BarChart>
      </ChartContainer>
    </div>
  );
}
