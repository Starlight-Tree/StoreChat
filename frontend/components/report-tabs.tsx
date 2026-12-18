"use client";

import type { KeyboardEvent, ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, Rectangle, XAxis, YAxis, type BarShapeProps } from "recharts";
import type { MonthlyReport } from "@/lib/api";
import { axisFor, formatAmount, formatGrowth, formatPercent, formatRounded, reportMonthLabel } from "@/lib/format";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

export const TABS = [
  { id: "sales", name: "売上" },
  { id: "products", name: "商品" },
  { id: "stock", name: "在庫" },
  { id: "members", name: "会員の来店" },
] as const;

export type TabId = (typeof TABS)[number]["id"];

type Figures = MonthlyReport["total"];

// カード（見本の .card）。値は、色の変数（ライト・ダークで切り替わる）から
const CARD = "rounded-xl border border-border bg-card shadow-[0_1px_2px_var(--card-shadow)]";
const SECTION = `${CARD} mt-3.5 px-5 pt-4 pb-[1.1rem]`;
// 凡例の印（四角）
const KEY = "before:mr-1.5 before:inline-block before:size-3 before:rounded-[3px] before:align-[-1px] before:content-['']";

/** タブの並び。矢印キーで移れる（選んでいるタブだけが Tab キーの対象） */
export function TabList({ tab, onTab }: { tab: TabId; onTab: (tab: TabId) => void }) {
  function move(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = TABS[(index + step + TABS.length) % TABS.length];
    if (!next) return;
    onTab(next.id);
    document.getElementById(`tab-${next.id}`)?.focus();
  }
  return (
    <div role="tablist" aria-label="集計の種類" className="mt-[1.1rem] mb-4 flex gap-1 border-b border-border">
      {TABS.map(({ id, name }, index) => (
        <button
          key={id}
          id={`tab-${id}`}
          type="button"
          role="tab"
          aria-selected={tab === id}
          aria-controls="report-panel"
          tabIndex={tab === id ? 0 : -1}
          className="-mb-px cursor-pointer border-0 border-b-2 border-transparent bg-transparent px-3.5 py-2 text-[14.5px] text-muted-foreground aria-selected:border-primary aria-selected:font-bold aria-selected:text-strong"
          onClick={() => onTab(id)}
          onKeyDown={(event) => move(event, index)}
        >
          {name}
        </button>
      ))}
    </div>
  );
}

/** 選んでいるタブの中身。数は、API が割り算まで済ませたものを、そのまま出す */
export function ReportPanel({ tab, report }: { tab: TabId; report: MonthlyReport }) {
  return (
    <div id="report-panel" role="tabpanel" aria-labelledby={`tab-${tab}`}>
      {tab === "sales" && <SalesPanel report={report} />}
      {tab === "products" && <ProductsPanel report={report} />}
      {tab === "stock" && <StockPanel report={report} />}
      {tab === "members" && <MembersPanel report={report} />}
    </div>
  );
}

function Kpis({ children }: { children: ReactNode }) {
  return <div className="grid grid-cols-4 gap-3 max-lg:grid-cols-2">{children}</div>;
}

function Kpi({ id, label, value, unit, note }: { id: string; label: string; value: string; unit?: string; note?: ReactNode }) {
  return (
    <div data-kpi={id} className={`${CARD} px-4 py-3.5`}>
      <div className="text-[12.5px] text-muted-foreground">{label}</div>
      <div className="text-[1.5rem] leading-[1.3] font-bold text-strong tabular-nums">
        {value}
        {unit && (
          <>
            {" "}
            <small className="text-[0.8rem] font-medium text-muted-foreground">{unit}</small>
          </>
        )}
      </div>
      <div className="min-h-[1.2em] text-[12.5px] text-muted-foreground">{note}</div>
    </div>
  );
}

/** 前年比などの増減。増えたら緑、減ったら赤。値がなければ「—」 */
function Growth({ ratio }: { ratio?: number }) {
  if (ratio === undefined) return <>—</>;
  return <span className={ratio >= 1 ? "text-up" : "text-down"}>{formatGrowth(ratio)}</span>;
}

function Section({ title, caption, children }: { title: string; caption?: string; children: ReactNode }) {
  return (
    <section className={SECTION}>
      <h2 className="text-base font-bold text-strong">{title}</h2>
      {caption && <p className="mb-2.5 text-[12.5px] text-muted-foreground">{caption}</p>}
      {children}
    </section>
  );
}

const Definition = ({ children }: { children: ReactNode }) => <p className="mt-3 text-[12.5px] text-muted-foreground">{children}</p>;

/** 数の列の見出し・セル（右そろえ） */
const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

// ===== 売上 =====

function SalesPanel({ report }: { report: MonthlyReport }) {
  const { total, stores } = report;
  const month = reportMonthLabel(report.month);
  const rows = stores.length > 1;
  return (
    <>
      <Kpis>
        <Kpi id="sales" label="売上" value={formatAmount(total.sales)} unit="円" note={<>前年比 <Growth ratio={total.sales_yoy} /></>} />
        <Kpi id="customers" label="客数" value={formatAmount(total.customers)} unit="人" note={<>前年比 <Growth ratio={total.customers_yoy} /></>} />
        <Kpi id="spend" label="客単価" value={formatRounded(total.spend)} unit="円" note={<>前年比 <Growth ratio={total.spend_yoy} /></>} />
        <Kpi id="units" label="販売数" value={formatAmount(total.units)} unit="個" note={report.product_count > 0 ? `${report.product_count} 商品の合計` : "合計"} />
      </Kpis>
      <Section title="月別の売上" caption="直近 12 か月と、前の年の同じ月（円）">
        <TrendChart points={report.trend} />
      </Section>
      <Section title="店舗別" caption={month}>
        <Table aria-label="店舗別の売上">
          <TableHeader>
            <TableRow>
              <TableHead className={HEAD}>店舗</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>売上（円）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>前年比</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>客数（人）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>客単価（円）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>割合</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {stores.map((store) => (
              <TableRow key={store.store_id}>
                <TableCell>{store.store_name}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.sales)}</TableCell>
                <TableCell className={NUM}><Growth ratio={store.figures.sales_yoy} /></TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.customers)}</TableCell>
                <TableCell className={NUM}>{formatRounded(store.figures.spend)}</TableCell>
                <TableCell className={NUM}>{formatPercent(store.sales_share)}</TableCell>
              </TableRow>
            ))}
            {rows && (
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
        <Definition>客単価 = 売上 ÷ 客数。前年比 = 前の年の同じ月との比。</Definition>
      </Section>
      <Section title="時間帯別の売上" caption={`${month}の合計（円）`}>
        {report.hours.length > 0 ? <HoursChart hours={report.hours} /> : <p className="text-[14px] text-muted-foreground">この月の時間帯別の売上は、まだありません。</p>}
      </Section>
    </>
  );
}

/** 棒 1 組ぶんのデータ。bar は「ラベル 金額円」で、描いた棒にも持たせる（表や数字と照らせるように） */
type Point = { label: string; now: number; before: number; bar: string };

function NamedBar(props: BarShapeProps) {
  return (
    <g data-bar={(props.payload as Point).bar}>
      <Rectangle {...props} />
    </g>
  );
}

function Chart({ data, config, name, withBefore }: { data: Point[]; config: ChartConfig; name: string; withBefore: boolean }) {
  const axis = axisFor(Math.max(...data.flatMap((point) => [point.now, point.before])));
  return (
    <div role="img" aria-label={name}>
      <div className="mb-1.5 flex gap-4 text-[12.5px] text-body">
        {withBefore && <span className={`${KEY} before:bg-chart-2`}>前の年の同じ月</span>}
        <span className={`${KEY} before:bg-chart-1`}>{withBefore ? "直近 12 か月" : "売上"}</span>
        <span className="ml-auto text-muted-foreground">単位: {axis.unitName}</span>
      </div>
      <ChartContainer config={config} className="aspect-auto h-48 w-full justify-start [&_.recharts-xAxis_.recharts-cartesian-axis-tick_text]:fill-foreground">
        <BarChart data={data} accessibilityLayer={false} margin={{ top: 8, right: 0, bottom: 0, left: 0 }} barGap={3} barCategoryGap="12%">
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" interval={0} height={24} tickLine={false} axisLine={{ stroke: "var(--input)" }} />
          <YAxis width={48} domain={[0, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / axis.unit)} />
          <ChartTooltip
            cursor={{ fill: "var(--tag)" }}
            isAnimationActive={false}
            content={
              <ChartTooltipContent
                formatter={(value, key) => (
                  <span>
                    {config[String(key)]?.label}: {formatAmount(Number(value))}円
                  </span>
                )}
              />
            }
          />
          {withBefore && <Bar dataKey="before" fill="var(--color-before)" maxBarSize={22} radius={[3, 3, 0, 0]} isAnimationActive={false} />}
          <Bar dataKey="now" fill="var(--color-now)" maxBarSize={22} radius={[3, 3, 0, 0]} isAnimationActive={false} shape={NamedBar} />
        </BarChart>
      </ChartContainer>
    </div>
  );
}

function TrendChart({ points }: { points: MonthlyReport["trend"] }) {
  const data = points.map((point) => {
    const label = `${Number(point.month.slice(5))}月`;
    return { label, now: point.sales, before: point.sales_last_year ?? 0, bar: `${label} ${formatAmount(point.sales)}円` };
  });
  const config: ChartConfig = { now: { label: "直近 12 か月", color: "var(--chart-1)" }, before: { label: "前の年の同じ月", color: "var(--chart-2)" } };
  return <Chart data={data} config={config} name="月別の売上の棒グラフ" withBefore />;
}

function HoursChart({ hours }: { hours: MonthlyReport["hours"] }) {
  const data = hours.map((hour) => {
    const label = `${hour.hour}時`;
    return { label, now: hour.sales, before: 0, bar: `${label} ${formatAmount(hour.sales)}円` };
  });
  return <Chart data={data} config={{ now: { label: "売上", color: "var(--chart-1)" } }} name="時間帯別の売上の棒グラフ" withBefore={false} />;
}

// ===== 商品 =====

const RANK = {
  A: "bg-tag text-primary",
  B: "bg-muted text-body",
  C: "border border-border text-muted-foreground",
} as const;

function ProductsPanel({ report }: { report: MonthlyReport }) {
  const month = reportMonthLabel(report.month);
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
      <div className="grid grid-cols-2 gap-3.5 max-lg:grid-cols-1">
        <Section title="カテゴリ別の売上" caption={`${month}。右は、全体に占める割合`}>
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
        </Section>
        <Section title="欠品が多い商品" caption={itemDays ? `欠品した日数の合計（店舗 × 日。のべ ${formatAmount(itemDays)} 日のうち）` : "欠品した日数の合計（店舗 × 日）"}>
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
        </Section>
      </div>
      <Section title="商品の ABC 分析" caption={`売上の大きい順。上位 ${report.top_products.length} 件（全 ${formatAmount(report.product_count)} 商品）`}>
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
      </Section>
    </>
  );
}

// ===== 在庫 =====

function StockPanel({ report }: { report: MonthlyReport }) {
  const { total, stores } = report;
  return (
    <>
      <Kpis>
        <Kpi id="stock" label="月末の在庫" value={formatAmount(total.month_end_stock)} unit="個" note="月の最後の日の在庫数" />
        <Kpi id="received" label="入荷" value={formatAmount(total.received)} unit="個" note="月の合計" />
        <Kpi id="stockout" label="欠品率" value={formatPercent(total.stockout_rate, 2)} note="商品 × 日のうち" />
        <Kpi id="turnover" label="在庫回転率" value={total.turnover === undefined ? "—" : total.turnover.toFixed(1)} unit="回" note="月の販売数 ÷ 平均在庫" />
      </Kpis>
      <Section title="店舗別の在庫" caption={reportMonthLabel(report.month)}>
        <Table aria-label="店舗別の在庫">
          <TableHeader>
            <TableRow>
              <TableHead className={HEAD}>店舗</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>月末の在庫（個）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>入荷（個）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>販売数（個）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>欠品率</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>在庫回転率（回）</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {stores.map((store) => (
              <TableRow key={store.store_id}>
                <TableCell>{store.store_name}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.month_end_stock)}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.received)}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.units)}</TableCell>
                <TableCell className={NUM}>{formatPercent(store.figures.stockout_rate, 2)}</TableCell>
                <TableCell className={NUM}>{store.figures.turnover === undefined ? "—" : store.figures.turnover.toFixed(1)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <Definition>欠品率 = 欠品した「商品 × 日」÷ 全部の「商品 × 日」。在庫回転率 = 月の販売数 ÷ 1 日あたりの平均在庫数。</Definition>
      </Section>
    </>
  );
}

// ===== 会員の来店 =====

function MembersPanel({ report }: { report: MonthlyReport }) {
  const { total, stores } = report;
  const amount = (figures: Figures) => formatRounded(figures.amount_per_visit);
  return (
    <>
      <Kpis>
        <Kpi id="visits" label="会員の来店" value={formatAmount(total.visits)} unit="回" note="店舗ごとの合計" />
        <Kpi id="members" label="来店した会員" value={formatAmount(total.visiting_members)} unit="人" note="店舗ごとの人数の合計" />
        <Kpi id="repeat" label="リピート率" value={formatPercent(total.repeat_rate)} note="月に 2 回以上来た会員" />
        <Kpi id="per-visit" label="1 回あたりの購入額" value={amount(total)} unit="円" note="会員の購入額 ÷ 来店回数" />
      </Kpis>
      <Section title="店舗別の会員の来店" caption={reportMonthLabel(report.month)}>
        <Table aria-label="店舗別の会員の来店">
          <TableHeader>
            <TableRow>
              <TableHead className={HEAD}>店舗</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>来店（回）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>来店した会員（人）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>リピート率</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>1 回あたりの購入額（円）</TableHead>
              <TableHead className={`${HEAD} ${NUM}`}>会員の売上の割合</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {stores.map((store) => (
              <TableRow key={store.store_id}>
                <TableCell>{store.store_name}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.visits)}</TableCell>
                <TableCell className={NUM}>{formatAmount(store.figures.visiting_members)}</TableCell>
                <TableCell className={NUM}>{formatPercent(store.figures.repeat_rate)}</TableCell>
                <TableCell className={NUM}>{amount(store.figures)}</TableCell>
                <TableCell className={NUM}>{formatPercent(store.figures.member_share)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <Definition>リピート率 = その月に 2 回以上来た会員 ÷ その月に来た会員。会員の売上の割合 = 会員の購入額 ÷ 店舗の売上。</Definition>
      </Section>
    </>
  );
}
