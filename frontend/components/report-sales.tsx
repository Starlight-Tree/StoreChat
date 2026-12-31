"use client";

import { memo, useState, type Key } from "react";
import { Area, Bar, BarChart, CartesianGrid, ComposedChart, Line, XAxis, YAxis } from "recharts";
import type { MonthlyReport } from "@/lib/api";
import { axisFor, formatAmount, formatPercent, formatRounded, fullPeriodLabel, lineAxisFor, partialDay } from "@/lib/format";
import { lastYearName } from "@/lib/report-summary";
import { NamedBar } from "./named-bar";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";
import { type Figures, KEY, LINE_KEY, KPI_ROW, KPI_ITEM, type KpiText, KpiBody, Growth, Definition, Tabs, type Row, breakdown } from "./report-parts";
import { HEAD, NUM } from "./table-classes";

/** 売上のページで、グラフに出せる指標。上の数を押して選ぶ */
export const METRICS = [
  { id: "sales", name: "売上", unit: "円" },
  { id: "customers", name: "客数", unit: "人" },
  { id: "spend", name: "客単価", unit: "円" },
] as const;

type Metric = (typeof METRICS)[number];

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

// グラフの共通の形（高さと、横軸の字の色）
const CHART = "aspect-auto h-48 w-full justify-start";
// 横軸の字は、本文の色にする。Recharts は字の色を style に書くので、! で上書きする（縦軸の字は、ui/chart.tsx が補助の灰色にする）
const AXIS = "[&_.recharts-xAxis-tick-labels_.recharts-cartesian-axis-tick-value]:fill-foreground!";

/** 月ごとの 1 点。値がない月は null（線をつながない）。point は「ラベル 値＋単位」で、今年の点に持たせる */
type TrendPoint = { label: string; now: number | null; before: number | null; point: string };

type DotProps = { key?: Key | null; index?: number; cx?: number; cy?: number; stroke?: string; payload?: TrendPoint };

/** 折れ線の点。値がない月は描かない。named なら、点の名前（データの point）を、要素にも持たせる */
export function dot(radius: number, named: boolean) {
  return function Dot({ key, cx, cy, stroke, payload }: Omit<DotProps, "payload"> & { payload?: { point: string } }) {
    if (typeof cx !== "number" || typeof cy !== "number" || Number.isNaN(cy)) return <g key={key} />;
    return (
      <g key={key} data-point={named ? payload?.point : undefined}>
        <circle cx={cx} cy={cy} r={radius} fill={stroke} />
      </g>
    );
  };
}

/** 最初の画面の折れ線の点。newest（最新の月）だけに、今年は丸と「今年」、前の年は「前年」を書く。2 つの値が近くても重ならないように、上の線は上、下の線は下へずらす */
function endDot(newest: number, thisYear: boolean) {
  return function EndDot({ key, index, cx, cy, stroke, payload }: DotProps) {
    if (typeof cx !== "number" || typeof cy !== "number" || Number.isNaN(cy)) return <g key={key} />;
    const { now, before } = payload ?? {};
    const higher = thisYear ? (now ?? 0) > (before ?? 0) : (before ?? 0) >= (now ?? 0);
    const shift = now == null || before == null ? 4 : higher ? -2 : 11;
    return (
      <g key={key} data-point={thisYear ? payload?.point : undefined}>
        {index === newest && (
          <>
            {thisYear && <circle cx={cx} cy={cy} r={11} fill={stroke} opacity={0.24} />}
            {thisYear && <circle cx={cx} cy={cy} r={5.5} fill={stroke} stroke="var(--card)" strokeWidth={2} />}
            <text x={cx + 15} y={cy + shift} className={`home-end-label text-[12px] ${thisYear ? "fill-strong font-semibold" : "fill-muted-foreground"}`}>
              {thisYear ? "今年" : "前年"}
            </text>
          </>
        )}
      </g>
    );
  };
}

/** 横軸の月の名前。「12月（12 日まで）」は、隣の月と重ならないように、日を 2 行目に書く */
function MonthTick({ x, y, payload }: { x?: number | string; y?: number | string; payload?: { value: string } }) {
  const [month, days] = (payload?.value ?? "").split("（");
  return (
    <text x={x} y={y} textAnchor="middle" className="recharts-cartesian-axis-tick-value">
      <tspan x={x} dy="0.71em">{month}</tspan>
      {days && <tspan x={x} dy="1.3em">（{days}</tspan>}
    </text>
  );
}

/**
 * 選んだ指標の、直近 12 か月（実線）と前の年の同じ月（灰色の点線）。
 * 動きを読む図なので、縦軸は 0 から始めない（客単価のように差が小さい指標でも、動きが見える）。客単価は、API が割った値を丸めて出す。
 * 最初の画面では、質問を 1 文字打つたびに親が描き直されるので、数が同じ間は描き直さない（memo）。
 * through は、最後の月のデータが月の途中までのときの、最後の日。その点へ向かう今年の線を点線にし、月の名前に日を添える（docs/adr/0088-month-to-date.md）。
 * home は最初の画面の形（docs/adr/0070-home-grid.md）。太くなめらかな線（どの月の点も通り、行き過ぎない）の下を塗り、丸は最新の月だけに置き、線の端に「今年」「前年」と書く。目盛りは上の値と同じ単位（売上は万円）にする。
 */
export const TrendChart = memo(function TrendChart({ points, metric, through, home }: { points: MonthlyReport["trend"]; metric: Metric; through?: number; home?: boolean }) {
  const pick = (point: MonthlyReport["trend"][number]) =>
    metric.id === "sales" ? [point.sales, point.sales_last_year] : metric.id === "customers" ? [point.customers, point.customers_last_year] : [point.spend, point.spend_last_year];
  // データのない月は、売上も客数も 0 で届く。0 の点は置かない
  const end = points.length - 1;
  const data: TrendPoint[] = points.map((point, i) => {
    const [now, before] = pick(point).map((value) => (value ? Math.round(value) : null)) as [number | null, number | null];
    const label = `${Number(point.month.slice(5))}月${through !== undefined && i === end ? `（${through} 日まで）` : ""}`;
    return { label, now, before, point: now === null ? "" : `${label} ${formatAmount(now)}${metric.unit}` };
  });
  const config: ChartConfig = { now: { label: "直近 12 か月", color: "var(--chart-1)" }, before: { label: "前年の同じ月", color: home ? "var(--muted-foreground)" : "var(--input)" } };
  const axis = lineAxisFor(data.flatMap((point) => [point.now, point.before]).filter((value): value is number => value !== null), metric.unit);
  const [unit, unitName] = !home ? [axis.unit, axis.unitName] : axis.max >= 1_000_000 ? [10_000, `万${metric.unit}`] : [1, metric.unit];
  // 6 桁の目盛り（120,000）は、いつもの幅に入らない
  const tickWidth = formatAmount(axis.max / unit).length > 6 ? 58 : 48;
  const cap = home ? "round" : undefined; // 前後の月にデータがない月も、点として見えるように
  const curve = home ? "monotone" : "linear";
  const thick = home ? 3 : 2;
  // 今年の線の、いちばん左の点から見た、最後の 1 区間の始まり（0〜1）。月の途中までのときに、ここで実線から点線に替える
  const oldest = data.findIndex((point) => point.now !== null);
  const turn = end > oldest ? (end - 1 - oldest) / (end - oldest) : 0;
  const newest = data.reduce((found, point, i) => (point.now === null ? found : i), -1);
  return (
    <div role="img" aria-label={`月別の${metric.name}の折れ線グラフ`}>
      <div className="chart-legend mb-1.5 flex gap-4 text-[12px] text-body">
        <span className={`${LINE_KEY} before:border-solid before:border-chart-1`}>直近 12 か月</span>
        <span className={`${LINE_KEY} before:border-dashed ${home ? "before:border-muted-foreground" : "before:border-input"}`}>前年の同じ月</span>
        <span className="ml-auto text-muted-foreground">単位: {unitName}</span>
      </div>
      <ChartContainer config={config} className={home ? CHART : `${CHART} ${AXIS}`}>
        <ComposedChart data={data} accessibilityLayer={false} margin={{ top: 8, right: home || through ? 16 : 0, bottom: 0, left: 0 }}>
          <CartesianGrid vertical={false} stroke="var(--border)" />
          <XAxis dataKey="label" interval={0} height={through ? 40 : 24} tick={through ? <MonthTick /> : undefined} tickLine={false} axisLine={{ stroke: home ? "var(--border)" : "var(--input)" }} padding={{ left: 24, right: 24 }} />
          <YAxis width={tickWidth} domain={[axis.min, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick / unit)} />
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
          {home && (
            <>
              <defs>
                <linearGradient id="trend-fill" x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0" stopColor="var(--color-now)" stopOpacity={0.5} />
                  <stop offset="1" stopColor="var(--color-now)" stopOpacity={0} />
                </linearGradient>
              </defs>
              <Area dataKey="now" type="monotone" stroke="none" fill="url(#trend-fill)" baseValue={axis.min} activeDot={false} tooltipType="none" isAnimationActive={false} />
            </>
          )}
          <Line dataKey="before" type={curve} stroke="var(--color-before)" strokeWidth={1.5} strokeDasharray="4 4" strokeLinecap={cap} dot={home ? endDot(newest, false) : dot(2, false)} activeDot={false} isAnimationActive={false} />
          {through && (
            <>
              {/* 同じ曲線を 2 回描き、turn の左は実線、右は点線だけが見えるように塗る（線を 2 本に分けると、つなぎ目で曲がり方が変わる） */}
              <defs>
                <linearGradient id="trend-closed">
                  <stop offset={turn} stopColor="var(--color-now)" />
                  <stop offset={turn} stopColor="var(--color-now)" stopOpacity={0} />
                </linearGradient>
                <linearGradient id="trend-open">
                  <stop offset={turn} stopColor="var(--color-now)" stopOpacity={0} />
                  <stop offset={turn} stopColor="var(--color-now)" />
                </linearGradient>
              </defs>
              <Line dataKey="now" type={curve} stroke="url(#trend-closed)" strokeWidth={thick} dot={false} activeDot={false} tooltipType="none" isAnimationActive={false} />
              <Line className="trend-open" dataKey="now" type={curve} stroke="url(#trend-open)" strokeWidth={thick} strokeDasharray="5 5" dot={false} activeDot={false} tooltipType="none" isAnimationActive={false} />
            </>
          )}
          {/* 月の途中までのときは、線を上の 2 本で描き、ここは点と吹き出しだけにする */}
          <Line dataKey="now" type={curve} stroke="var(--color-now)" strokeWidth={through ? 0 : thick} strokeLinecap={cap} dot={home ? endDot(newest, true) : dot(3, true)} activeDot={{ r: 4 }} isAnimationActive={false} />
        </ComposedChart>
      </ChartContainer>
    </div>
  );
});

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
