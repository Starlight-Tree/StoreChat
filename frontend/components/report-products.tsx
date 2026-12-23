"use client";

import type { MonthlyReport } from "@/lib/api";
import { formatAmount, formatPercent } from "@/lib/format";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";
import { Kpis, Kpi, Definition, Tabs } from "./report-parts";
import { HEAD, NUM } from "./table-classes";

const RANK = {
  A: "bg-tag text-primary",
  B: "bg-muted text-body",
  C: "border border-border text-muted-foreground",
} as const;

export function ProductsPanel({ report }: { report: MonthlyReport }) {
  const largest = Math.max(...report.categories.map((category) => category.sales), 0);
  const itemDays = report.stockouts[0]?.item_days;
  return (
    <>
      <Kpis>
        {report.classes.map((item) => (
          <Kpi key={item.class} id={`class-${item.class.toLowerCase()}`} label={`${item.class} ランク`} value={String(item.products)} unit="商品" note={`売上の ${formatPercent(item.sales_share)}`} />
        ))}
        <Kpi id="products" label="商品の数" value={String(report.product_count)} unit="商品" note={`${report.category_count} カテゴリ`} />
      </Kpis>
      <Tabs
        label="商品の内訳"
        tabs={[
          {
            id: "categories",
            name: "カテゴリ別",
            caption: "右は、全体に占める割合",
            content: (
              <div role="group" aria-label="カテゴリ別の売上">
                {report.categories.length === 0 && <p className="text-[14px] text-muted-foreground">この月の商品の集計は、まだありません。</p>}
                {report.categories.map((category) => (
                  <div key={category.category_id} className="grid grid-cols-[5.5rem_1fr_7.5rem_3.2rem] items-center gap-2.5 py-1.5 text-[14px] tabular-nums">
                    <span>{category.category_name}</span>
                    <span className="h-[0.7rem] rounded-[3px] bg-muted" aria-hidden="true">
                      <span className="block h-full rounded-[3px] bg-chart-1" style={{ width: `${largest ? (100 * category.sales) / largest : 0}%` }} />
                    </span>
                    <span className="text-right">{formatAmount(category.sales)} 円</span>
                    <span className="text-right">{formatPercent(category.share)}</span>
                  </div>
                ))}
              </div>
            ),
          },
          {
            id: "stockouts",
            name: "欠品",
            caption: itemDays ? `欠品した日数の合計（店舗 × 日。のべ ${formatAmount(itemDays)} 日のうち）` : "欠品した日数の合計（店舗 × 日）",
            content: (
              <>
                <Table aria-label="欠品が多い商品">
                  <TableHeader>
                    <TableRow>
                      <TableHead className={HEAD}>商品</TableHead>
                      <TableHead className={HEAD}>カテゴリ</TableHead>
                      <TableHead className={`${HEAD} ${NUM}`}>欠品（日）</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {report.stockouts.map((product) => (
                      <TableRow key={product.product_id}>
                        <TableCell>{product.product_name}</TableCell>
                        <TableCell>{product.category_name}</TableCell>
                        <TableCell className={NUM}>{formatAmount(product.stockout_days)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
                {report.stockouts.length === 0 && <p className="mt-2 text-[14px] text-muted-foreground">欠品した商品は、ありません。</p>}
              </>
            ),
          },
          {
            id: "abc",
            name: "ABC 分析",
            caption: `売上の大きい順。上位 ${report.top_products.length} 件（全 ${formatAmount(report.product_count)} 商品）`,
            content: (
              <>
                <Table aria-label="商品の ABC 分析">
                  <TableHeader>
                    <TableRow>
                      <TableHead className={`${HEAD} ${NUM}`}>順位</TableHead>
                      <TableHead className={HEAD}>商品</TableHead>
                      <TableHead className={HEAD}>カテゴリ</TableHead>
                      <TableHead className={`${HEAD} ${NUM}`}>売上（円）</TableHead>
                      <TableHead className={`${HEAD} ${NUM}`}>販売数（個）</TableHead>
                      <TableHead className={`${HEAD} ${NUM}`}>累計の割合</TableHead>
                      <TableHead className={HEAD}>ランク</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {report.top_products.map((product) => (
                      <TableRow key={product.product_id}>
                        <TableCell className={NUM}>{product.rank}</TableCell>
                        <TableCell>{product.product_name}</TableCell>
                        <TableCell>{product.category_name}</TableCell>
                        <TableCell className={NUM}>{formatAmount(product.sales)}</TableCell>
                        <TableCell className={NUM}>{formatAmount(product.units)}</TableCell>
                        <TableCell className={NUM}>{formatPercent(product.cumulative_share)}</TableCell>
                        <TableCell>
                          <span className={`inline-grid size-6 place-items-center rounded-md text-[12px] font-bold ${RANK[product.class]}`}>{product.class}</span>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
                <Definition>売上の大きい順に足していき、累計が 70% までを A、90% までを B、残りを C にする。</Definition>
              </>
            ),
          },
        ]}
      />
    </>
  );
}
