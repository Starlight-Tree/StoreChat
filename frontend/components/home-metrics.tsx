"use client";

import Link from "next/link";
import { useId, useState, type CSSProperties } from "react";
import type { HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount, formatGrowth, periodLabel } from "@/lib/format";
import { reportQuestion } from "@/lib/report-summary";
import { REORDER_TAB } from "@/lib/stockout-risk";
import { type Metric, METRICS, type Series } from "./home-data";
import { Growth } from "./report-parts";

/** 最初の画面の「追っている指標」のカード（docs/adr/0068-home-briefing.md） */

/** 12 か月の小さな線。今年は実線（下を薄く塗り、最新の月に丸）、前年は点線（凡例は、下の推移のグラフにある）。データのない月では、線を切る。幅も高さも、置いた所いっぱいに伸ばす */
function Spark({ now, last }: Series) {
  const fill = useId();
  const values = [...now, ...last].filter((v): v is number => !!v);
  if (now.length < 2 || values.length === 0) return null;
  const low = Math.min(...values);
  const span = Math.max(...values) - low || 1;
  const x = (i: number) => (i / (now.length - 1)) * 116 + 2;
  const y = (v: number) => 30 - ((v - low) / span) * 26;
  // 続いている月ごとの線。1 か月だけのときは、同じ点を 2 つ並べて、点にする（丸い端で描かれる）
  const runs = (series: (number | undefined)[]) => {
    const found: string[][] = [];
    let run: string[] = [];
    series.forEach((v, i) => {
      if (!v) {
        run = [];
        return;
      }
      if (run.length === 0) found.push(run);
      run.push(`${x(i).toFixed(1)},${y(v).toFixed(1)}`);
    });
    return found.map((points) => (points.length === 1 ? [...points, ...points] : points).join(" "));
  };
  const lines = runs(now);
  const end = lines.at(-1)?.split(" ").at(-1);
  return (
    <svg viewBox="0 0 120 32" preserveAspectRatio="none" className="home-spark mt-auto h-9 w-full overflow-visible" aria-hidden>
      <defs>
        <linearGradient id={fill} x1="0" x2="0" y1="0" y2="1">
          <stop offset="0" stopColor="var(--chart-1)" stopOpacity={0.36} />
          <stop offset="1" stopColor="var(--chart-1)" stopOpacity={0} />
        </linearGradient>
      </defs>
      {lines.map((points) => {
        const xs = points.split(" ").map((point) => point.split(",")[0]);
        return <polygon key={points} points={`${xs[0]},32 ${points} ${xs.at(-1)},32`} fill={`url(#${fill})`} />;
      })}
      {runs(last).map((points) => (
        <polyline key={points} points={points} fill="none" stroke="var(--muted-foreground)" strokeWidth="1.2" strokeDasharray="3 3" opacity="0.7" vectorEffect="non-scaling-stroke" />
      ))}
      {lines.map((points) => (
        <polyline key={points} points={points} fill="none" stroke="var(--primary)" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
      ))}
      {/* 長さ 0 の線の、丸い端で描く（縦横の比が変わっても、丸のまま） */}
      {end && <path d={`M${end}h0`} stroke="var(--primary)" strokeWidth="7" strokeLinecap="round" vectorEffect="non-scaling-stroke" />}
    </svg>
  );
}

/** 追える指標の数の上限（API と同じ） */
const MAX_METRICS = 4;

/** 欠品リスクの件数。「高 2・中 5・低 9」 */
const riskCounts = ({ high_risk, medium_risk, low_risk }: StockReorderResult) =>
  `高 ${formatAmount(high_risk)}・中 ${formatAmount(medium_risk)}・低 ${formatAmount(low_risk)}`;

export type Ask = (question: string) => void;

/** 指標 1 つの枠。選んだ指標には、枠の印を付ける */
const METRIC_CARD =
  "flex h-full w-full flex-col gap-1.5 rounded-lg border border-transparent bg-card px-4 pt-3.5 pb-3 text-left transition-colors hover:border-input aria-pressed:border-primary";
/** 指標の名前と、前年比など。右上の「外す」の分は空ける */
const METRIC_HEAD = "flex flex-wrap items-baseline justify-between gap-x-2 pr-5 text-[12px] text-muted-foreground";
const METRIC_VALUE = "home-metric-value text-[22px] leading-[1.35] font-semibold whitespace-nowrap text-strong tabular-nums";

/** 値と、そのすぐ右の前年比の札。前の年のデータがなければ「前年比 —」 */
export function MetricValue({ metric, report }: { metric: Metric; report: MonthlyReport }) {
  const value = metric.value?.(report);
  const ratio = metric.growth?.(report);
  const tint = formatGrowth(ratio).startsWith("+") ? "bg-up/8" : formatGrowth(ratio).startsWith("-") ? "bg-down/8" : "bg-muted";
  return (
    <>
      <span className={METRIC_VALUE}>
        {value ?? "—"}
        {value && metric.unit && <small className="ml-[3px] text-[12px] font-medium text-muted-foreground">{metric.unit}</small>}
      </span>
      {metric.growth &&
        (ratio === undefined ? (
          <span className="text-[12px] text-muted-foreground">前年比 —</span>
        ) : (
          <span className={`rounded-full px-2 text-[12px] leading-[22px] font-semibold tabular-nums ${tint}`}>
            <span className="sr-only">前年比 </span>
            <Growth ratio={ratio} />
          </span>
        ))}
    </>
  );
}

/** 指標を外すボタン。カーソルを当てるか、キーボードで移ると見える */
export const DropButton = ({ label, onDrop }: { label: string; onDrop: () => void }) => (
  <button
    type="button"
    onClick={onDrop}
    aria-label={`${label}を外す`}
    className="absolute top-1.5 right-1.5 flex size-[24px] items-center justify-center rounded text-[12px] text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-border focus-visible:opacity-100"
  >
    ×
  </button>
);

/** 追っている指標。足す・外す・グラフに出す。グラフに出している指標（.home-metric-lead）は、本文の欄が 1280px 以上のときは、推移のグラフが大きい指標として出すので、並びには出さない（globals.css） */
export function HomeMetrics({
  report, reorder, save, drop, shown, chosen, onPick, onAsk,
}: {
  report: MonthlyReport;
  reorder?: StockReorderResult;
  /** 並びを覚える。覚えてある並びを読めていないときは undefined（足す・外すを出さない） */
  save?: (next: HomeMetric[]) => void;
  drop?: (metric: Metric) => void;
  shown: Metric[];
  chosen?: Metric;
  onPick: (id: HomeMetric) => void;
  onAsk: Ask;
}) {
  const [picking, setPicking] = useState(false);
  const month = periodLabel(report.period);
  const rest = METRICS.filter((metric) => !shown.includes(metric));
  const full = shown.length >= MAX_METRICS;
  // 列の数。--all は全部を並べるとき、--small はグラフに出している指標を除いて並べるとき
  const columns = { "--all": shown.length, "--small": Math.max(shown.length - (chosen ? 1 : 0), 1) } as CSSProperties;
  return (
    <section aria-labelledby="cards-title" className="home-metrics min-w-0 text-[13px]">
      <div className="home-metrics-head flex min-h-7 items-center gap-3 px-1">
        <h2 id="cards-title" className="text-[12px] font-medium text-muted-foreground">
          追っている指標
        </h2>
        <span className="text-[12px] text-muted-foreground">{month}</span>
        <div className="relative ml-auto">
          <button
            type="button"
            aria-haspopup="menu"
            aria-expanded={picking}
            onClick={() => setPicking(!picking)}
            disabled={rest.length === 0 || full || !save}
            title={!save ? "指標を読めませんでした。画面を開き直すと、変えられます" : full ? `${MAX_METRICS} つまで。外してから足せます` : undefined}
            className="rounded-md px-1 py-1 text-[12px] text-primary hover:bg-muted disabled:text-muted-foreground"
          >
            ＋ 指標を足す
          </button>
          {picking && !full && (
            <ul role="menu" aria-label="足す指標" className="absolute right-0 z-20 mt-1 w-40 rounded-lg border border-border bg-popover p-1 shadow-md">
              {rest.map((metric) => (
                <li key={metric.id} role="none">
                  <button
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      save?.([...shown, metric].map((m) => m.id));
                      setPicking(false);
                    }}
                    className="w-full rounded-md px-2 py-1 text-left hover:bg-muted"
                  >
                    {metric.label}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>
      <ul className="home-metric-list mt-1.5 grid grid-cols-2 gap-4" style={columns}>
        {shown.map((metric) => (
          <li key={metric.id} className={`group relative min-w-0 ${metric === chosen ? "home-metric-lead" : ""}`}>
            {metric.id === "risk" ? (
              <RiskCard metric={metric} reorder={reorder} />
            ) : (
              <MetricCard metric={metric} report={report} month={month} pressed={metric.line ? metric === chosen : undefined} onPress={() => (metric.line ? onPick(metric.id) : onAsk(reportQuestion(metric.view, report)))} />
            )}
            {drop && <DropButton label={metric.label} onDrop={() => drop(metric)} />}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** 指標 1 つ。線のある指標（pressed が true か false）は、押すとグラフに出す。線の無い指標は、その質問を入力欄に入れる */
function MetricCard({ metric, report, month, pressed, onPress }: { metric: Metric; report: MonthlyReport; month: string; pressed?: boolean; onPress: () => void }) {
  const line = metric.line?.(report);
  return (
    <button type="button" aria-pressed={pressed} onClick={onPress} className={METRIC_CARD}>
      <span className={METRIC_HEAD}>
        <span data-metric-label>{metric.label}</span>
        {!metric.growth && <span>{month}</span>}
      </span>
      <span className="flex flex-wrap items-center gap-x-2.5">
        <MetricValue metric={metric} report={report} />
      </span>
      {line && <Spark {...line} />}
      {/* 読み上げの名前は、見える文字（指標・値・前年比）＋押したときの動き。見える文字を名前に含める（WCAG 2.5.3） */}
      <span className="sr-only">（{metric.label}{metric.line ? "をグラフに出す" : "について聞く"}）</span>
    </button>
  );
}

/** 欠品リスク。数は発注点の一覧から（docs/adr/0069-stockout-terms.md）。押すと一覧へ */
function RiskCard({ metric, reorder }: { metric: Metric; reorder?: StockReorderResult }) {
  const high = reorder?.high_risk ?? 0;
  const medium = reorder?.medium_risk ?? 0;
  const low = reorder?.low_risk ?? 0;
  const all = high + medium + low || 1;
  return (
    <Link href={REORDER_TAB} className={METRIC_CARD} aria-label={reorder ? undefined : `${metric.label}。件数は出せません。発注点の一覧を開く`}>
      <span className={METRIC_HEAD}>
        <span data-metric-label>{metric.label}</span>
        <span>{reorder ? `${dayLabel(reorder.as_of)} の在庫から` : "\u00a0"}</span>
      </span>
      {/* 数は、下の読み上げ用の文にまとめる */}
      <span className={`flex items-baseline gap-3 ${METRIC_VALUE}`} aria-hidden>
        {reorder ? `高 ${formatAmount(high)}` : "—"}
        {reorder && <span className="text-[15.5px] font-medium text-body">中 {formatAmount(medium)}</span>}
      </span>
      <span className="mt-auto flex h-2.5 gap-[2px] [&>span]:rounded-[3px]" aria-hidden>
        <span style={{ flex: high / all, background: "var(--destructive)" }} />
        <span style={{ flex: medium / all, background: "var(--chart-2)" }} />
        <span style={{ flex: low / all, background: "var(--border)" }} />
      </span>
      {/* 帯の凡例を兼ねる */}
      <span className="text-[12px] text-muted-foreground tabular-nums" aria-hidden>
        {reorder ? riskCounts(reorder) : "\u00a0"}
      </span>
      {reorder && <span className="sr-only">{riskCounts(reorder)}。発注点の一覧を開く</span>}
    </Link>
  );
}
