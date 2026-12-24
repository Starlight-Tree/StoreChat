"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import type { HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount, formatGrowth, formatPercent, formatRounded, reportMonthLabel } from "@/lib/format";
import { reportQuestion, type ReportView } from "@/lib/report-summary";
import { REORDER_TAB } from "./action-alerts";
import { Growth } from "./report-parts";

/**
 * 最初の画面の「まとめ」（docs/adr/0068-home-briefing.md。ロードマップ 5-35）。
 * 題（だれの・いつまでのデータか）→ 質問の欄（chat.tsx）→ 今日のまとめ → 追っている指標 → くわしく見る。広い画面では、右に要対応（chat.tsx）。
 * 店長には担当の店舗だけ（API がしぼる）。月の集計が読めないときは、まとめと指標を出さない。
 */

/** 最初の画面が読む数。月の集計と発注点を、開くたびに 1 回ずつ読む（発注点は、要対応と共用） */
export type HomeData = { loaded: boolean; report?: MonthlyReport; reorder?: StockReorderResult };

async function read<T>(url: string, signal: AbortSignal): Promise<T | undefined> {
  try {
    const response = await fetch(url, { cache: "no-store", signal });
    return response.ok ? ((await response.json()) as T) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * active になったときに、月の集計と発注点を読む。読めないもの（401 も）は undefined のまま。
 * 401 でもログイン画面へは移らない（質問の候補の読み込みと同じ。ログインの切れは、質問を送ったときに分かる。T-82）。
 */
export function useHomeData(active: boolean): HomeData {
  const [data, setData] = useState<HomeData>({ loaded: false });
  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    void Promise.all([
      read<MonthlyReport>("/api/reports/monthly", controller.signal),
      read<StockReorderResult>("/api/inventory/reorder-points", controller.signal),
    ]).then(([report, reorder]) => {
      if (!controller.signal.aborted) setData({ loaded: true, report, reorder });
    });
    return () => controller.abort();
  }, [active]);
  return data;
}

/** 空の画面の題。だれの・いつまでのデータか。月の集計が読めないときは「まとめ」だけ */
export function HomeTitle({ data }: { data: HomeData }) {
  const { loaded, report, reorder } = data;
  const title = report ? `${report.scope ? report.scope.store_name : "全店舗"}のまとめ` : "まとめ";
  return (
    <div className="mb-4 flex items-baseline gap-4 px-1">
      <h1 className="text-[19px] leading-[1.5] font-semibold text-strong">{loaded ? title : "\u00a0"}</h1>
      {reorder && <span className="text-[13px] text-muted-foreground">{dayLabel(reorder.as_of)} までのデータ</span>}
    </div>
  );
}

type Series = { now: number[]; last: (number | undefined)[] };
type Metric = {
  id: HomeMetric;
  label: string;
  view: ReportView;
  value?: (r: MonthlyReport) => string | undefined;
  unit?: string;
  growth?: (r: MonthlyReport) => number | undefined;
  line?: (r: MonthlyReport) => Series;
};

const rate = (part: number, whole: number) => (whole > 0 ? part / whole : undefined);

/** 追える指標（API の HomeMetric と同じ 6 つ）。押すと、その指標のレポートの質問を入力欄に入れる。切れるおそれは、発注点の一覧へ */
const METRICS: Metric[] = [
  {
    id: "sales", label: "売上", view: "sales", unit: "万円",
    value: (r) => formatAmount(Math.round(r.total.sales / 10000)), growth: (r) => r.total.sales_yoy,
    line: (r) => ({ now: r.trend.map((t) => t.sales), last: r.trend.map((t) => t.sales_last_year) }),
  },
  {
    id: "customers", label: "客数", view: "sales", unit: "人",
    value: (r) => formatAmount(r.total.customers), growth: (r) => r.total.customers_yoy,
    line: (r) => ({ now: r.trend.map((t) => t.customers), last: r.trend.map((t) => t.customers_last_year) }),
  },
  {
    id: "spend", label: "客単価", view: "sales", unit: "円",
    value: (r) => (r.total.spend === undefined ? undefined : formatRounded(r.total.spend)), growth: (r) => r.total.spend_yoy,
    line: (r) => ({ now: r.trend.map((t) => t.spend ?? 0), last: r.trend.map((t) => t.spend_last_year) }),
  },
  // 切れるおそれ（docs/adr/0067-stockout-risk.md・docs/adr/0069-stockout-terms.md）。数は発注点の一覧から（在庫が 1 以上の組だけ）
  { id: "risk", label: "切れるおそれ", view: "stock" },
  {
    id: "stockout", label: "欠品率", view: "stock",
    value: (r) => {
      const found = r.total.stockout_rate ?? rate(r.total.stockout_item_days, r.total.item_days);
      return found === undefined ? undefined : formatPercent(found, 2);
    },
  },
  {
    id: "repeat", label: "リピート率", view: "members",
    value: (r) => {
      const found = r.total.repeat_rate ?? rate(r.total.repeat_members, r.total.visiting_members);
      return found === undefined ? undefined : formatPercent(found);
    },
  },
];

/** 12 か月の小さな線。今年は実線、前年は点線（凡例はカードの下） */
function Spark({ now, last }: Series) {
  const values = [...now, ...last.filter((v): v is number => v !== undefined)];
  if (now.length < 2 || values.length === 0) return null;
  const low = Math.min(...values);
  const span = Math.max(...values) - low || 1;
  const x = (i: number) => (i / (now.length - 1)) * 116 + 2;
  const y = (v: number) => 30 - ((v - low) / span) * 26;
  const path = (series: (number | undefined)[]) =>
    series.map((v, i) => (v === undefined ? "" : `${x(i).toFixed(1)},${y(v).toFixed(1)}`)).filter(Boolean).join(" ");
  return (
    <svg viewBox="0 0 120 32" className="mt-1.5 h-8 w-full" aria-hidden>
      <polyline points={path(last)} fill="none" stroke="var(--muted-foreground)" strokeWidth="1.2" strokeDasharray="3 3" opacity="0.7" />
      <polyline points={path(now)} fill="none" stroke="var(--primary)" strokeWidth="1.8" />
    </svg>
  );
}

/** 覚えていない人の指標（API と同じ初めの 4 つ） */
const DEFAULT_METRICS: HomeMetric[] = ["sales", "customers", "spend", "risk"];
/** 前年比が、この幅以上動いたら「変わった」とみなす（ADR-0068。置いた値で、出典はない） */
const MOVED = 0.02;
/** まとめの文の行の上限（Shopify のホームの気づきと同じく 3 件まで） */
const MAX_LINES = 3;

/** 追える指標の数の上限（API と同じ） */
const MAX_METRICS = 4;

/**
 * その人の追っている指標を読む。読めないときは、初めの 4 つ。
 * 足す・外すと、すぐ画面を替えて、API に覚えさせる（端末をまたいで同じ。覚えられなければ、前の並びに戻す）
 */
function useTracked(): [HomeMetric[] | undefined, (next: HomeMetric[]) => void] {
  const [tracked, setTracked] = useState<HomeMetric[]>();
  useEffect(() => {
    const controller = new AbortController();
    void read<{ metrics: HomeMetric[] }>("/api/home-metrics", controller.signal).then((found) => {
      if (!controller.signal.aborted) setTracked(found?.metrics.filter((id) => METRICS.some((m) => m.id === id)) ?? DEFAULT_METRICS);
    });
    return () => controller.abort();
  }, []);
  function save(next: HomeMetric[]) {
    const before = tracked;
    setTracked(next);
    void fetch("/api/home-metrics", { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ metrics: next }) })
      .then((response) => {
        if (!response.ok) setTracked(before);
      })
      .catch(() => setTracked(before));
  }
  return [tracked, save];
}

/** 「12.0% 少ない」の形 */
function moved(ratio: number): string {
  const text = formatGrowth(ratio);
  return `${text.slice(1)} ${text.startsWith("+") ? "多い" : "少ない"}`;
}

/** まとめの 1 行。ask は「なぜ？」で入れる質問、href は「一覧を見る」の行き先 */
type Line = { key: string; text: string; ask?: string; href?: string };

/** 追っている指標で、変わったことだけを、決まった型の文にする。売上が動いたときは、客数と客単価のどちらが動いたかを添え、客数・客単価の行は出さない */
function digestLines(report: MonthlyReport, reorder: StockReorderResult | undefined, tracked: HomeMetric[]): Line[] {
  const { total } = report;
  const movedBy = (ratio?: number) => (ratio !== undefined && Math.abs(ratio - 1) >= MOVED ? ratio : undefined);
  const ask = reportQuestion("sales", report);
  const lines: Line[] = [];
  const sales = tracked.includes("sales") ? movedBy(total.sales_yoy) : undefined;
  if (sales !== undefined) {
    const customers = movedBy(total.customers_yoy);
    const spend = movedBy(total.spend_yoy);
    const why = [
      customers === undefined ? undefined : `客数が${customers > 1 ? "増えた" : "減った"}`,
      spend === undefined ? undefined : `客単価が${spend > 1 ? "上がった" : "下がった"}`,
    ].filter(Boolean);
    lines.push({ key: "sales", text: `売上が前の年より ${moved(sales)}。${why.length ? `${why.join("・")}。` : ""}`, ask });
  } else {
    for (const [id, subject, ratio] of [["customers", "客数", total.customers_yoy], ["spend", "客単価", total.spend_yoy]] as const) {
      const found = tracked.includes(id) ? movedBy(ratio) : undefined;
      if (found !== undefined) lines.push({ key: id, text: `${subject}が前の年より ${moved(found)}。`, ask });
    }
  }
  // 切れるおそれは、高の組があるとき（docs/adr/0069-stockout-terms.md）。要対応の「切れるおそれが高い」と同じ数。行き先は発注点の一覧
  if (tracked.includes("risk") && reorder && reorder.high_risk > 0) {
    lines.push({ key: "risk", text: `切れるおそれが高い商品が ${formatAmount(reorder.high_risk)} 件ある。`, href: REORDER_TAB });
  }
  return lines.slice(0, MAX_LINES);
}

/** 質問の欄の下の、今日のまとめ・追っている指標・くわしく見る。月の集計が読めないときは出さない。文の「なぜ？」は、その条件の質問を入力欄に入れる（送らない）。
 * 3 つは、最初の画面の格子（globals.css の .home-grid）の区画 digest・metrics・more に入る */
export function HomeBriefing({ data, onAsk }: { data: HomeData; onAsk: (question: string) => void }) {
  const [tracked, save] = useTracked();
  const [picking, setPicking] = useState(false);
  const { report, reorder } = data;
  if (!report || !tracked) return null;
  const month = reportMonthLabel(report.month).replace(/^\d+ 年 /, "");
  const lines = digestLines(report, reorder, tracked);
  const shown = tracked.map((id) => METRICS.find((m) => m.id === id)).filter((m): m is Metric => m !== undefined);
  const rest = METRICS.filter((m) => !tracked.includes(m.id));
  // 指標の帯の 1 つ。縦の罫線で区切る（1 つ目の左と、最後の右は、余白なし）
  const cell = (i: number) => `home-metric-cell group relative min-w-0 ${i > 0 ? "sm:border-l sm:border-border" : ""} ${i % 2 === 1 ? "max-sm:border-l max-sm:border-border" : ""}`;
  const inner = (i: number, count: number) =>
    `home-metric-card block w-full pt-3.5 pb-3 text-left transition-colors hover:bg-muted ${i === 0 ? "pr-4 pl-1" : i === count - 1 ? "pr-1 pl-4" : "px-4"}`;
  return (
    <>
      <section aria-labelledby="digest-title" className="mt-9 min-w-0 px-1 text-[14px] [grid-area:digest]">
        <h2 id="digest-title" className="text-[13px] font-medium text-muted-foreground">
          今日のまとめ（追っている指標で、変わったことだけ）
        </h2>
        <ul className="mt-2.5 flex flex-col gap-3.5">
          {lines.length === 0 && <li className="text-[22px] leading-[1.45] font-medium text-strong">大きく変わった指標は、ありません。</li>}
          {lines.map((line) => (
            <li key={line.key} className="flex items-center gap-5">
              <span className="min-w-0 flex-1 text-[26px] leading-[1.45] font-medium text-strong">{line.text}</span>
              {/* 「なぜ？」は質問に進む（青い枠）、「一覧を見る」は移るだけ（灰の枠） */}
              {line.href ? (
                <Link href={line.href} className="flex min-h-10 shrink-0 items-center rounded-full border border-border px-[18px] text-[14px] text-foreground hover:bg-muted">
                  一覧を見る
                </Link>
              ) : (
                <button
                  type="button"
                  onClick={() => line.ask && onAsk(line.ask)}
                  className="flex min-h-10 shrink-0 items-center rounded-full border border-primary px-[18px] text-[14px] font-medium text-primary hover:bg-primary/10"
                >
                  なぜ？
                </button>
              )}
            </li>
          ))}
        </ul>
        <p className="mt-2.5 text-[13px] text-muted-foreground">
          {month} の数を、前の年の {month} と比べています。
        </p>
      </section>

      <section aria-labelledby="cards-title" className="home-metrics mt-10 min-w-0 text-[14px] [grid-area:metrics]">
        <div className="flex items-baseline justify-between px-1">
          <h2 id="cards-title" className="text-[13px] font-medium text-muted-foreground">
            追っている指標
          </h2>
          <div className="relative">
            <button
              type="button"
              aria-haspopup="menu"
              aria-expanded={picking}
              onClick={() => setPicking(!picking)}
              disabled={rest.length === 0 || tracked.length >= MAX_METRICS}
              title={tracked.length >= MAX_METRICS ? `${MAX_METRICS} つまで。外してから足せます` : undefined}
              className="rounded-md px-1 py-1.5 text-[13px] text-primary hover:bg-muted disabled:text-muted-foreground"
            >
              ＋ 指標を足す
            </button>
            {picking && tracked.length < MAX_METRICS && (
              <ul role="menu" aria-label="足す指標" className="absolute right-0 z-20 mt-1 w-40 rounded-lg border border-border bg-popover p-1 shadow-md">
                {rest.map((metric) => (
                  <li key={metric.id} role="none">
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        save([...tracked, metric.id]);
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
        <ul className="home-metric-list mt-2 grid grid-cols-2 border-y border-border sm:grid-cols-4">
          {shown.map((metric, i) => {
            // 外すボタンは、カーソルを当てるか、キーボードで移ると見える。1 つだけのときは出さない
            const remove = shown.length > 1 && (
              <button
                type="button"
                onClick={() => save(tracked.filter((id) => id !== metric.id))}
                aria-label={`${metric.label}を外す`}
                className="absolute top-1.5 right-1.5 flex size-5 items-center justify-center rounded text-[12px] text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-border focus-visible:opacity-100"
              >
                ×
              </button>
            );
            const label = (
              <span data-metric-label className="block text-[13px] text-muted-foreground">
                {metric.label}
              </span>
            );
            if (metric.id === "risk") {
              const high = reorder?.high_risk ?? 0;
              const medium = reorder?.medium_risk ?? 0;
              const low = reorder?.low_risk ?? 0;
              const all = high + medium + low || 1;
              return (
                <li key={metric.id} className={cell(i)}>
                  <Link href={REORDER_TAB} className={inner(i, shown.length)} aria-label={`切れるおそれ（高 ${high}・中 ${medium}・低 ${low}）。発注点の一覧を開く`}>
                    {label}
                    <span className="metric-value flex items-baseline gap-3 text-[24px] leading-[1.35] font-semibold whitespace-nowrap text-strong tabular-nums">
                      {reorder ? `高 ${formatAmount(high)}` : "—"}
                      {reorder && <span className="text-[17px] font-medium text-body">中 {formatAmount(medium)}</span>}
                    </span>
                    <span className="metric-sub block text-[13px] text-muted-foreground">{reorder ? `${dayLabel(reorder.as_of)} の在庫から` : "\u00a0"}</span>
                    <span className="metric-line mt-[18px] flex h-1.5 gap-[2px] overflow-hidden" aria-hidden>
                      <span style={{ flex: high / all, background: "var(--destructive)" }} />
                      <span style={{ flex: medium / all, background: "var(--chart-2)" }} />
                      <span style={{ flex: low / all, background: "var(--border)" }} />
                    </span>
                    {/* 帯の凡例を兼ねる（docs/adr/0069-stockout-terms.md） */}
                    <span className="mt-1.5 block text-[12px] text-muted-foreground tabular-nums">
                      {reorder ? `高 ${formatAmount(high)}・中 ${formatAmount(medium)}・低 ${formatAmount(low)}` : "\u00a0"}
                    </span>
                  </Link>
                  {remove}
                </li>
              );
            }
            const value = metric.value?.(report);
            return (
              <li key={metric.id} className={cell(i)}>
                {/* 読み上げの名前は、見える文字（指標・値・前年比）＋「…について聞く」。見える文字を名前に含める（WCAG 2.5.3） */}
                <button type="button" onClick={() => onAsk(reportQuestion(metric.view, report))} className={inner(i, shown.length)}>
                  {label}
                  <span className="metric-value block text-[24px] leading-[1.35] font-semibold whitespace-nowrap text-strong tabular-nums">
                    {value ?? "—"}
                    {value && metric.unit && <small className="ml-[3px] text-[13px] font-medium text-muted-foreground">{metric.unit}</small>}
                  </span>
                  <span className="metric-sub block min-h-[1.2em] text-[13px] text-muted-foreground">
                    {metric.growth ? (
                      <>
                        前年比 <Growth ratio={metric.growth(report)} />
                      </>
                    ) : (
                      month
                    )}
                  </span>
                  {metric.line && <Spark {...metric.line(report)} />}
                  <span className="sr-only">（{metric.label}について聞く）</span>
                </button>
                {remove}
              </li>
            );
          })}
        </ul>
        {shown.some((metric) => metric.line) && (
          <p className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 px-1 text-[13px] text-muted-foreground">
            <span>{month}。線は 12 か月</span>
            <span className="flex items-center gap-1.5">
              <span className="inline-block h-0.5 w-4 bg-primary" />
              今年
            </span>
            <span className="flex items-center gap-1.5">
              <span className="inline-block w-4 border-t-2 border-dashed border-muted-foreground" />
              前の年
            </span>
          </p>
        )}
      </section>

      <p className="mt-7 min-w-0 px-1 text-[14px] text-muted-foreground [grid-area:more]">
        くわしく見る → レポート（
        {[
          { name: "売上", href: "/reports#sales" },
          { name: "商品", href: "/reports#products" },
          { name: "在庫", href: "/reports#stock" },
          { name: "会員の来店", href: "/reports#members" },
        ].map(({ name, href }, i) => (
          <span key={href}>
            {i > 0 && "・"}
            {/* 文の中のリンクは、色だけでなく下線でも分ける（WCAG 1.4.1） */}
            <Link href={href} className="text-primary underline underline-offset-[3px] hover:decoration-2">
              {name}
            </Link>
          </span>
        ))}
        ）
      </p>
    </>
  );
}
