"use client";

import Link from "next/link";
import { memo, useEffect, useRef, useState } from "react";
import type { HomeMetric, MonthlyReport } from "@/lib/api";
import { inMan, partialDay, periodLabel } from "@/lib/format";
import { whyAsk } from "@/lib/report-summary";
import { ActionAlerts } from "./action-alerts";
import { CategoryShare } from "./category-share";
import { type HomeData, type Metric, METRICS, metricsOf, type Tracked } from "./home-data";
import { type Ask, HomeMetrics, MetricValue, SwapMetric } from "./home-metrics";
import { isCompared, RankingBars, type RankingBar } from "./ranking-bars";
import { KEY, LINE_KEY } from "./report-parts";
import { METRICS as TREND_METRICS, TrendChart } from "./trend-chart";
import { Button } from "./ui/button";

/** 最初の画面の、まとめのカードの下の区画（並びは docs/adr/0070-home-grid.md） */

/** 格子の 1 区画。枠の線は引かず、地の濃淡で分ける（docs/adr/0070-home-grid.md） */
const CARD = "min-w-0 rounded-lg bg-card p-5 text-[13px]";
const CARD_TITLE = "text-[15.5px] font-semibold text-strong";
/** 文の中や見出しの横のリンク。色だけでなく下線でも分ける（WCAG 1.4.1） */
const LINK = "text-primary underline underline-offset-[3px] hover:decoration-2";

/**
 * カードの下の、追っている指標・推移のグラフ・要対応・店舗別の売上（店長はカテゴリ別）・カテゴリ別の構成（本部だけ）。
 * それぞれ、最初の画面の格子（globals.css の .home-grid）の 1 区画。狭い画面では、この順に 1 列で並ぶ。
 * 月の集計が読めないときは要対応だけを、要対応（docs/adr/0063-action-alerts.md）が無いときはその区画を除いて出す。
 */
export function HomePanels({ data, tracked, save, disabled, onAsk, onSend }: { data: HomeData; tracked: Tracked; save?: (next: HomeMetric[]) => void; disabled: boolean; onAsk: Ask; onSend: Ask }) {
  const [picked, setPicked] = useState<HomeMetric>();
  // 入れ替えると、押した鉛筆が消える。キーボードの位置を見失わないように、新しいカード（グラフに出たときは、グラフ）へ移す
  const placed = useRef<HomeMetric>(undefined);
  useEffect(() => {
    if (!placed.current) return;
    const card = document.querySelector<HTMLElement>(`[data-metric="${placed.current}"] > :is(button, a)`);
    placed.current = undefined;
    (card?.offsetParent ? card : document.querySelector<HTMLElement>(".home-trend"))?.focus({ preventScroll: true });
  }, [tracked]);
  const { report, reorder, events } = data;
  // 発注点以下も、行事の足りない見込みも無ければ、要対応は出さない
  const low = reorder && reorder.total > 0 ? reorder : undefined;
  const due = events && events.rows.length > 0 ? events : undefined;
  const alerts = (low || due) && (
    <aside className={`home-aside ${CARD}`}>
      <ActionAlerts reorder={low} events={due} />
    </aside>
  );
  if (!report || !tracked) return alerts || null;

  const shown = metricsOf(tracked);
  // グラフに出す指標。選んでいないか、外したときは、線のある最初の 1 つ
  const chosen = shown.find((metric) => metric.line && metric.id === picked) ?? shown.find((metric) => metric.line);
  const choices = METRICS.filter((metric) => !shown.includes(metric));
  // from を to に入れ替えて（from が無ければ足して）、並びを覚える。グラフに出していた指標なら、線があれば、替えた指標をグラフに出す
  const change =
    save &&
    ((to: Metric, from?: Metric) => {
      placed.current = to.id;
      if (from && from === chosen) setPicked(to.line ? to.id : undefined);
      save((from ? shown.map((metric) => (metric === from ? to : metric)) : [...shown, to]).map((metric) => metric.id));
    });
  return (
    <>
      <HomeMetrics report={report} reorder={reorder} change={change} shown={shown} choices={choices} chosen={chosen} onPick={setPicked} onAsk={onAsk} />
      {chosen && <HomeTrend report={report} metric={chosen} choices={choices} change={change} disabled={disabled} onSend={onSend} />}
      {alerts}
      <Ranking report={report} />
      {/* 店長の画面には、カテゴリ別の棒が出るので、重ねて出さない */}
      {!report.scope && report.categories.length > 1 && <CategoryShare report={report} className={`home-share flex flex-col gap-4 ${CARD}`} titleClass={CARD_TITLE} />}
    </>
  );
}

/**
 * 選んだ指標の、12 か月の推移。本文の欄が 1280px 以上のときは、大きい指標を兼ねて右上に置き、値と前の年の値も出す（.home-wide）。
 * それより狭いときは、値は上の指標の並びにあるので、グラフだけを出す（globals.css）
 */
function HomeTrend({ report, metric, choices, change, disabled, onSend }: { report: MonthlyReport; metric: Metric; choices: Metric[]; change?: (to: Metric, from?: Metric) => void; disabled: boolean; onSend: Ask }) {
  const trend = TREND_METRICS.find((item) => item.id === metric.id);
  const before = metric.lastYear?.(report);
  // 「なぜ？」に答えられるのは、売上だけ（docs/adr/0080-why-sales-changed.md）
  const why = metric.id === "sales" ? whyAsk(report) : undefined;
  const place = useRef<HTMLElement>(null);
  // 広い画面では、押した指標が並びから消える。キーボードの位置を見失わないように、ここへ移す
  useEffect(() => {
    const pressed = document.activeElement;
    if (pressed instanceof HTMLElement && pressed.closest(".home-metric-lead") && pressed.offsetParent === null) place.current?.focus({ preventScroll: true });
  }, [metric.id]);
  if (!trend) return null;
  return (
    <section ref={place} tabIndex={-1} aria-label={`${metric.label}の推移`} className={`home-trend group relative ${CARD}`}>
      <h2 className={`home-trend-title ${CARD_TITLE}`}>
        <span className="home-narrow">{metric.label}の推移</span>
        {/* 大きい指標を兼ねるときは、ほかの指標のカードと同じ形の名前 */}
        <span className="home-wide">
          {periodLabel(report.period)}の{metric.label}
        </span>
      </h2>
      <div className="home-wide flex-wrap items-center gap-x-2.5">
        <MetricValue metric={metric} report={report} />
        {before && (
          <span className={`ml-auto text-[12px] text-muted-foreground tabular-nums ${LINE_KEY} before:border-dashed before:border-muted-foreground`}>
            前年 {periodLabel(report.compare_period)} {before} {metric.unit}
          </span>
        )}
      </div>
      <TrendChart points={report.trend} metric={trend} through={partialDay(report.period)} home />
      <div className="home-trend-actions mt-4 flex items-center gap-4">
        {why && (
          // 質問に進むボタンは、枠が灰色で、文字は標準の色（青は、ページへのリンクだけ）
          <Button type="button" variant="outline" size="none" className="flex min-h-10 shrink-0 items-center rounded-full px-4 text-[13px] font-medium text-foreground" disabled={disabled} onClick={() => onSend(why.question)}>
            {why.name}
          </Button>
        )}
        <Link href="/reports#sales" className={LINK}>
          レポートで見る
        </Link>
      </div>
      {change && (
        <span className="home-wide">
          <SwapMetric metric={metric} choices={choices} shown onSwap={(to) => change(to, metric)} />
        </span>
      )}
    </section>
  );
}

/** 横棒に出す数の上限 */
const MAX_BARS = 10;

/** 最新の月の売上の横棒。大きい順に 10 件まで。本部が全店舗を見るときは店舗別で、前の年の位置と前年比も出す（押すと、その店舗のレポートへ）。店長にはカテゴリ別。質問を打つ間は描き直さない（memo） */
const Ranking = memo(function Ranking({ report }: { report: MonthlyReport }) {
  const title = report.scope ? "カテゴリ別の売上" : "店舗別の売上";
  const items: (Omit<RankingBar, "text"> & { href?: string })[] = report.scope
    ? report.categories.map((item) => ({ label: item.category_name, value: item.sales }))
    : report.stores.map((item) => ({ label: item.store_name, value: item.figures.sales, last: item.figures.sales_last_year, growth: item.figures.sales_yoy, href: `/reports?month=${report.month}&store_id=${item.store_id}#sales` }));
  if (items.length === 0) return null;
  const bars = items
    .sort((a, b) => b.value - a.value)
    .slice(0, MAX_BARS)
    .map((item) => ({ ...item, text: `${inMan(item.value)} 万円` }));
  return (
    <section aria-labelledby="home-ranking-title" className={`home-ranking ${CARD}`}>
      <div className="mb-3 flex flex-wrap items-baseline gap-x-3">
        <h2 id="home-ranking-title" className={CARD_TITLE}>
          {title}
        </h2>
        <span className="text-[12px] text-muted-foreground">{periodLabel(report.period)}</span>
        <Link href="/reports#sales" className={`ml-auto ${LINK}`}>
          レポートで見る
        </Link>
      </div>
      {isCompared(bars) && (
        <div className="mb-1.5 flex gap-4 text-[12px] text-muted-foreground">
          <span className={`${KEY} before:bg-chart-1`}>今年</span>
          <span className="before:mr-1.5 before:inline-block before:h-3.5 before:w-0.5 before:bg-strong before:align-[-2px] before:content-['']">前年</span>
          <span className="ml-auto pr-2">前年比</span>
        </div>
      )}
      <div className="home-bars relative">
        <RankingBars name={`${title}の棒グラフ`} bars={bars} />
        {/* 棒グラフは 1 枚の絵（role="img"）なので、押せる所は、その上に、棒 1 本ずつの行の高さで重ねる */}
        {!report.scope && (
          <ul className="absolute inset-x-[-0.5rem] inset-y-0 flex flex-col">
            {bars.map(({ label, href }) => href && (
              <li key={href} className="min-h-0 flex-1">
                <Link href={href} prefetch={false} aria-label={`${label}の売上のレポートを開く`} className="block h-full rounded-md hover:bg-foreground/5" />
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
});
