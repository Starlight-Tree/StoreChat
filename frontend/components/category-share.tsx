"use client";

import { memo } from "react";
import { Pie, PieChart, Sector, type PieSectorShapeProps } from "recharts";
import type { MonthlyReport } from "@/lib/api";
import { formatAmount, formatPercent, monthOnlyLabel } from "@/lib/format";
import { ChartContainer } from "./ui/chart";

/** カテゴリの色。番号で決めて、順位が変わっても同じ色にする（色は globals.css の --category-1〜6） */
const colorOf = (id: number) => (id >= 1 && id <= 6 ? `var(--category-${id})` : "var(--input)");

const inMan = (yen: number) => formatAmount(Math.round(yen / 10000));

const Slice = (props: PieSectorShapeProps) => (
  <g data-slice={props.payload.category_name}>
    <Sector {...props} fill={colorOf(props.payload.category_id)} stroke="none" />
  </g>
);

/**
 * 最新の月の売上の、カテゴリ別の構成（docs/adr/0070-home-grid.md）。輪と、名前・金額・割合の一覧。
 * 並びはカテゴリの番号の順（隣り合う色が見分けられる並び）。数は一覧で読めるので、輪は読み上げに 1 つの絵として渡す。
 */
export const CategoryShare = memo(function CategoryShare({ report, className, titleClass }: { report: MonthlyReport; className: string; titleClass: string }) {
  const items = [...report.categories].sort((a, b) => a.category_id - b.category_id);
  return (
    <section aria-labelledby="home-share-title" className={className}>
      <div className="flex items-baseline gap-x-3">
        <h2 id="home-share-title" className={titleClass}>
          カテゴリ別の構成
        </h2>
        <span className="text-[13px] text-muted-foreground">{monthOnlyLabel(report.month)}</span>
      </div>
      <div className="relative mx-auto my-auto size-[216px]" role="img" aria-label="カテゴリ別の売上の構成の円グラフ">
        <ChartContainer config={{}} className="aspect-square size-full">
          <PieChart accessibilityLayer={false}>
            <Pie data={items} dataKey="sales" nameKey="category_name" innerRadius={70} outerRadius={102} startAngle={90} endAngle={-270} paddingAngle={1.6} isAnimationActive={false} shape={Slice} />
          </PieChart>
        </ChartContainer>
        <span className="absolute inset-0 flex flex-col items-center justify-center text-[13px] text-muted-foreground">
          売上
          <span className="text-[24px] leading-[1.25] font-semibold text-strong">{inMan(report.total.sales)}</span>
          万円
        </span>
      </div>
      <ul className="flex flex-col gap-2.5 tabular-nums">
        {items.map((item) => (
          <li key={item.category_id} className="grid grid-cols-[12px_minmax(0,1fr)_auto_3rem] items-center gap-x-2.5">
            <span className="size-3 rounded-[4px]" style={{ background: colorOf(item.category_id) }} aria-hidden />
            <span>{item.category_name}</span>
            <span className="text-muted-foreground">{inMan(item.sales)} 万円</span>
            <span className="text-right font-semibold text-strong">{formatPercent(item.share)}</span>
          </li>
        ))}
      </ul>
    </section>
  );
});
