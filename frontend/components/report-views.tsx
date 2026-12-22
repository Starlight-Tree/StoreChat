"use client";

import { useState, type Key, type KeyboardEvent, type ReactNode } from "react";
import { Bar, BarChart, CartesianGrid, Line, LineChart, Rectangle, XAxis, YAxis, type BarShapeProps } from "recharts";
import type { MonthlyReport } from "@/lib/api";
import { axisFor, formatAmount, formatGrowth, formatPercent, formatRounded, lineAxisFor, reportMonthLabel } from "@/lib/format";
import { OutlookPanel } from "./outlook";
import { ReorderPanel } from "./reorder";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

/** 集計の 4 つのページ。左の欄の「レポート」の区画で切り替える */
export const VIEWS = [
  { id: "sales", name: "売上" },
  { id: "products", name: "商品" },
  { id: "stock", name: "在庫" },
  { id: "members", name: "会員の来店" },
] as const;

export type ViewId = (typeof VIEWS)[number]["id"];

type Figures = MonthlyReport["total"];

// 凡例の印（四角）
const KEY = "before:mr-1.5 before:inline-block before:size-3 before:rounded-[3px] before:align-[-1px] before:content-['']";
// 凡例の印（線）。実線か点線かは、使う側で足す
const LINE_KEY = "before:mr-1.5 before:inline-block before:w-5 before:border-t-2 before:align-middle before:content-['']";

/** 選んでいるページの中身。数は、API が割り算まで済ませたものを、そのまま出す */
export function ReportPanel({ view, report }: { view: ViewId; report: MonthlyReport }) {
  return (
    <div className="mt-[1.1rem]">
      {view === "sales" && <SalesPanel report={report} />}
      {view === "products" && <ProductsPanel report={report} />}
      {view === "stock" && <StockPanel report={report} />}
      {view === "members" && <MembersPanel report={report} />}
    </div>
  );
}

// 指標の並び。枠で囲まず、左から並べる。欄が狭いときは 2 列（1 行に並べると、大きい数の単位が次の行に落ちる）。幅は、画面でなくこの欄で見る
const KPI_ROW = "grid grid-cols-2 gap-x-10 gap-y-3 border-b border-border @min-[40rem]:flex";
// 指標 1 つ。下の線は、売上のページで選んだ指標の印に使う（ほかは透明で、高さだけそろえる）
const KPI_ITEM = "-mb-px border-b-2 border-transparent pb-2.5";

/** 指標の帯（商品・在庫・会員の来店）。押せない、読むだけの数 */
function Kpis({ children }: { children: ReactNode }) {
  return (
    <div className="@container">
      <div className={KPI_ROW}>{children}</div>
    </div>
  );
}

type KpiText = { label: string; value: string; unit?: string; note?: ReactNode };

/** 指標 1 つの中身（名前・数・補足）。ボタンの中にも置くので、span で組む */
function KpiBody({ label, value, unit, note }: KpiText) {
  return (
    <>
      <span className="block text-[12.5px] text-muted-foreground">{label}</span>
      <span data-value className="block text-[1.5rem] leading-[1.3] font-bold whitespace-nowrap text-strong tabular-nums">
        {value}
        {unit && (
          <>
            {" "}
            <small className="text-[0.8rem] font-medium text-muted-foreground">{unit}</small>
          </>
        )}
      </span>
      <span className="block min-h-[1.2em] text-[12.5px] text-muted-foreground">{note}</span>
    </>
  );
}

function Kpi({ id, ...text }: { id: string } & KpiText) {
  return (
    <div data-kpi={id} className={KPI_ITEM}>
      <KpiBody {...text} />
    </div>
  );
}

/** 前年比などの増減。増えたら緑、減ったら赤。丸めて 0 と、値がないときは、色を付けない */
function Growth({ ratio }: { ratio?: number }) {
  const text = formatGrowth(ratio);
  return <span className={text.startsWith("+") ? "text-up" : text.startsWith("-") ? "text-down" : undefined}>{text}</span>;
}

const Definition = ({ children }: { children: ReactNode }) => <p className="mt-3 text-[12.5px] text-muted-foreground">{children}</p>;

type Tab = { id: string; name: string; caption?: string; content: ReactNode };

/** ページの中のタブ。矢印キーで移れる（選んでいるタブだけが Tab キーの対象） */
function Tabs({ label, tabs }: { label: string; tabs: Tab[] }) {
  const [selected, setSelected] = useState(tabs[0]?.id);
  const current = tabs.find((item) => item.id === selected) ?? tabs[0];
  function move(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = tabs[(index + step + tabs.length) % tabs.length];
    if (!next) return;
    setSelected(next.id);
    document.getElementById(`tab-${next.id}`)?.focus();
  }
  return (
    <>
      <div role="tablist" aria-label={label} className="mt-4 flex gap-1 border-b border-border">
        {tabs.map(({ id, name }, index) => (
          <button
            key={id}
            id={`tab-${id}`}
            type="button"
            role="tab"
            aria-selected={current?.id === id}
            aria-controls="report-panel"
            tabIndex={current?.id === id ? 0 : -1}
            className="-mb-px cursor-pointer border-0 border-b-2 border-transparent bg-transparent px-3.5 py-2 text-[14.5px] text-muted-foreground aria-selected:border-primary aria-selected:font-bold aria-selected:text-strong"
            onClick={() => setSelected(id)}
            onKeyDown={(event) => move(event, index)}
          >
            {name}
          </button>
        ))}
      </div>
      {current && (
        <div id="report-panel" role="tabpanel" aria-labelledby={`tab-${current.id}`} className="pt-4">
          {current.caption && <p className="mb-2.5 text-[12.5px] text-muted-foreground">{current.caption}</p>}
          {current.content}
        </div>
      )}
    </>
  );
}

/** 数の列の見出し・セル（右そろえ） */
const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

// ===== 売上 =====

/** 売上のページで、グラフに出せる指標。上の数を押して選ぶ */
const METRICS = [
  { id: "sales", name: "売上", unit: "円" },
  { id: "customers", name: "客数", unit: "人" },
  { id: "spend", name: "客単価", unit: "円" },
] as const;

type Metric = (typeof METRICS)[number];

function SalesPanel({ report }: { report: MonthlyReport }) {
  const { total, stores, regions } = report;
  const [metric, setMetric] = useState<Metric>(METRICS[0]);
  const month = reportMonthLabel(report.month);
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
        <TrendChart points={report.trend} metric={metric} />
      </div>
      <div className="mt-2">
        <Tabs
          label="売上の内訳"
          tabs={[
            ...breakdown(regions, stores, (head, rows) => <SalesTable label={`${head}別の売上`} head={head} rows={rows} total={total} />),
            {
              id: "hours",
              name: "時間帯別",
              caption: `${month}の売上の合計（円）`,
              content: report.hours.length > 0 ? <HoursChart hours={report.hours} /> : <p className="text-[14px] text-muted-foreground">この月の時間帯別の売上は、まだありません。</p>,
            },
          ]}
        />
      </div>
    </>
  );
}

/** 売上・客数・客単価の表（地域別・店舗別）。行が 2 つ以上のときは、最後に合計を出す */
function SalesTable({ label, head, rows, total }: { label: string; head: string; rows: Row[]; total: Figures }) {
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
      <Definition>客単価 = 売上 ÷ 客数。前年比 = 前の年の同じ月との比。</Definition>
    </>
  );
}

/** 棒 1 本ぶんのデータ。bar は「ラベル 金額円」で、描いた棒にも持たせる（表や数字と照らせるように） */
type Point = { label: string; now: number; bar: string };

function NamedBar(props: BarShapeProps) {
  return (
    <g data-bar={(props.payload as Point).bar}>
      <Rectangle {...props} />
    </g>
  );
}

// グラフの共通の形（高さと、横軸の字の色）
const CHART = "aspect-auto h-48 w-full justify-start [&_.recharts-xAxis_.recharts-cartesian-axis-tick_text]:fill-foreground";

/** 月ごとの 1 点。値がない月は null（線をつながない）。point は「ラベル 値＋単位」で、今年の点に持たせる */
type TrendPoint = { label: string; now: number | null; before: number | null; point: string };

type DotProps = { key?: Key | null; cx?: number; cy?: number; stroke?: string; payload?: TrendPoint };

/** 折れ線の点。値がない月は描かない */
function dot(radius: number, named: boolean) {
  return function Dot({ key, cx, cy, stroke, payload }: DotProps) {
    if (typeof cx !== "number" || typeof cy !== "number" || Number.isNaN(cy)) return <g key={key} />;
    return (
      <g key={key} data-point={named ? payload?.point : undefined}>
        <circle cx={cx} cy={cy} r={radius} fill={stroke} />
      </g>
    );
  };
}

/**
 * 選んだ指標の、直近 12 か月（実線）と前の年の同じ月（灰色の点線）。
 * 動きを読む図なので、縦軸は 0 から始めない（客単価のように差が小さい指標でも、動きが見える）。客単価は、API が割った値を丸めて出す。
 */
function TrendChart({ points, metric }: { points: MonthlyReport["trend"]; metric: Metric }) {
  const pick = (point: MonthlyReport["trend"][number]) =>
    metric.id === "sales" ? [point.sales, point.sales_last_year] : metric.id === "customers" ? [point.customers, point.customers_last_year] : [point.spend, point.spend_last_year];
  // データのない月は、売上も客数も 0 で届く。0 の点は置かない
  const data: TrendPoint[] = points.map((point) => {
    const [now, before] = pick(point).map((value) => (value ? Math.round(value) : null)) as [number | null, number | null];
    const label = `${Number(point.month.slice(5))}月`;
    return { label, now, before, point: now === null ? "" : `${label} ${formatAmount(now)}${metric.unit}` };
  });
  const config: ChartConfig = { now: { label: "直近 12 か月", color: "var(--chart-1)" }, before: { label: "前の年の同じ月", color: "var(--input)" } };
  const axis = lineAxisFor(data.flatMap((point) => [point.now, point.before]).filter((value): value is number => value !== null), metric.unit);
  return (
    <div role="img" aria-label={`月別の${metric.name}の折れ線グラフ`}>
      <div className="mb-1.5 flex gap-4 text-[12.5px] text-body">
        <span className={`${LINE_KEY} before:border-solid before:border-chart-1`}>直近 12 か月</span>
        <span className={`${LINE_KEY} before:border-dashed before:border-input`}>前の年の同じ月</span>
        <span className="ml-auto text-muted-foreground">単位: {axis.unitName}</span>
      </div>
      <ChartContainer config={config} className={CHART}>
        <LineChart data={data} accessibilityLayer={false} margin={{ top: 8, right: 0, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" interval={0} height={24} tickLine={false} axisLine={{ stroke: "var(--input)" }} padding={{ left: 24, right: 24 }} />
          <YAxis width={48} domain={[axis.min, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / axis.unit)} />
          <ChartTooltip
            cursor={{ stroke: "var(--input)", strokeDasharray: "2 2" }}
            isAnimationActive={false}
            content={
              <ChartTooltipContent
                formatter={(value, key) => (
                  <span>
                    {config[String(key)]?.label}: {formatAmount(Number(value))}
                    {metric.unit}
                  </span>
                )}
              />
            }
          />
          <Line dataKey="before" type="linear" stroke="var(--color-before)" strokeWidth={1.5} strokeDasharray="4 4" dot={dot(2, false)} activeDot={false} isAnimationActive={false} />
          <Line dataKey="now" type="linear" stroke="var(--color-now)" strokeWidth={2} dot={dot(3, true)} activeDot={{ r: 4 }} isAnimationActive={false} />
        </LineChart>
      </ChartContainer>
    </div>
  );
}

/** 時間帯別の売上。1 つの系列の、時間ごとの合計なので、棒（0 から） */
function HoursChart({ hours }: { hours: MonthlyReport["hours"] }) {
  const data: Point[] = hours.map((hour) => {
    const label = `${hour.hour}時`;
    return { label, now: hour.sales, bar: `${label} ${formatAmount(hour.sales)}円` };
  });
  const config: ChartConfig = { now: { label: "売上", color: "var(--chart-1)" } };
  const axis = axisFor(Math.max(...data.map((point) => point.now)));
  return (
    <div role="img" aria-label="時間帯別の売上の棒グラフ">
      <div className="mb-1.5 flex gap-4 text-[12.5px] text-body">
        <span className={`${KEY} before:bg-chart-1`}>売上</span>
        <span className="ml-auto text-muted-foreground">単位: {axis.unitName}</span>
      </div>
      <ChartContainer config={config} className={CHART}>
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

// ===== 商品 =====

const RANK = {
  A: "bg-tag text-primary",
  B: "bg-muted text-body",
  C: "border border-border text-muted-foreground",
} as const;

function ProductsPanel({ report }: { report: MonthlyReport }) {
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

// ===== 在庫 =====

function StockPanel({ report }: { report: MonthlyReport }) {
  const { total, stores, regions } = report;
  return (
    <>
      <Kpis>
        <Kpi id="stock" label="月末の在庫" value={formatAmount(total.month_end_stock)} unit="個" note="月の最後の日の在庫数" />
        <Kpi id="received" label="入荷" value={formatAmount(total.received)} unit="個" note="月の合計" />
        <Kpi id="stockout" label="欠品率" value={formatPercent(total.stockout_rate, 2)} note="商品 × 日のうち" />
        <Kpi id="turnover" label="在庫回転率" value={total.turnover === undefined ? "—" : total.turnover.toFixed(1)} unit="回" note="月の販売数 ÷ 平均在庫" />
      </Kpis>
      <Tabs
        label="在庫の内訳"
        tabs={[
          ...breakdown(regions, stores, (head, rows) => <StockTable label={`${head}別の在庫`} head={head} rows={rows} />),
          // 欠品の見込みは、月と関係なく、データの最後の日の時点。店舗を選んでいれば、その店舗だけ（docs/adr/0052-stock-outlook.md）
          { id: "outlook", name: "欠品の見込み", content: <OutlookPanel storeId={report.scope?.store_id} /> },
          // 発注点も、同じ時点・同じ店舗の絞り込み（docs/adr/0053-reorder-point.md）
          { id: "reorder", name: "発注点", content: <ReorderPanel storeId={report.scope?.store_id} /> },
        ]}
      />
    </>
  );
}

/** 表の 1 行（地域か店舗）。数は、API が割り算まで済ませたもの */
type Row = { id: number; name: string; figures: Figures; share?: number };

/** 内訳のタブ（地域別・店舗別）。地域の小計は、本部が全店舗を見るときだけ届く */
function breakdown(regions: MonthlyReport["regions"], stores: MonthlyReport["stores"], table: (head: string, rows: Row[]) => ReactNode): Tab[] {
  const byStore = { id: "stores", name: "店舗別", content: table("店舗", stores.map((store) => ({ id: store.store_id, name: store.store_name, figures: store.figures, share: store.sales_share }))) };
  if (regions.length === 0) return [byStore];
  const byRegion = { id: "regions", name: "地域別", content: table("地域", regions.map((region) => ({ id: region.region_id, name: region.region_name, figures: region.figures, share: region.sales_share }))) };
  return [byRegion, byStore];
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
              <TableCell className={NUM}>{row.figures.turnover === undefined ? "—" : row.figures.turnover.toFixed(1)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Definition>欠品率 = 欠品した「商品 × 日」÷ 全部の「商品 × 日」。在庫回転率 = 月の販売数 ÷ 1 日あたりの平均在庫数。</Definition>
    </>
  );
}

// ===== 会員の来店 =====

function MembersPanel({ report }: { report: MonthlyReport }) {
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
