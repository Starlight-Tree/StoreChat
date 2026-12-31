"use client";

import Link from "next/link";
import { memo, useEffect, useRef, useState, type ReactNode } from "react";
import type { HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount, metricName, monthOnlyLabel, partialDay, periodLabel } from "@/lib/format";
import { againstLastYear, digestAsks, whyAsk } from "@/lib/report-summary";
import { SHOP } from "@/lib/shop";
import { riskAsks, riskLink } from "@/lib/stockout-risk";
import { EXAMPLES } from "@/lib/suggestions";
import { ActionAlerts } from "./action-alerts";
import { CategoryShare } from "./category-share";
import { ExampleRow } from "./example-row";
import { type HomeData, inMan, type Metric, METRICS, type Tracked } from "./home-data";
import { type Ask, DropButton, HomeMetrics, MetricValue } from "./home-metrics";
import { BAR, HOME_PILL } from "./page-bar";
import { isCompared, RankingBars, type RankingBar } from "./ranking-bars";
import { Growth, KEY, LINE_KEY } from "./report-parts";
import { METRICS as TREND_METRICS, TrendChart } from "./report-sales";
import { isStale } from "./stale-stock";
import { itemHref } from "./stock-trend";
import { Button } from "./ui/button";

/**
 * 最初の画面の「まとめ」（docs/adr/0068-home-briefing.md。並びは docs/adr/0070-home-grid.md。ロードマップ 5-35）。
 * 題（だれの・いつまでのデータか）→ まとめと質問のカード（質問の欄は chat.tsx）→ 追っている指標 → 推移のグラフ（広い画面では、大きい指標を兼ねる）→ 要対応 → 店舗別の売上。
 * 店長には担当の店舗だけ（API がしぼる）。月の集計が読めないときは、質問の欄と要対応だけを出す。
 */

/** 前の年の同じ月と比べられるか。追っている売上・客数・客単価のどれも、前の年のデータがなければ、比べられない */
function comparable(report: MonthlyReport, tracked: HomeMetric[]): boolean {
  const growths = METRICS.filter((metric) => metric.growth && tracked.includes(metric.id)).map((metric) => metric.growth?.(report));
  return growths.length === 0 || growths.some((ratio) => ratio !== undefined);
}

/** 数の時点。月の集計の最後の日。月の集計が読めないときは、発注点の在庫の日 */
const asOfDay = ({ report, reorder }: HomeData) => report?.period.to ?? reorder?.as_of;

/** 空の画面の題。何のお店の・だれの・いつの時点のデータか。右上のガイドのアイコンと同じ高さに置く。月と、何と比べたかは、まとめの文に書く。月の集計が読めないときは「まとめ」だけ */
export function HomeTitle({ data }: { data: HomeData }) {
  const { loaded, report } = data;
  const asOf = asOfDay(data);
  const title = report ? `${SHOP.name} ${report.scope?.store_name ?? "全店舗"}` : "まとめ";
  return (
    <div className="home-title flex min-h-7 items-center gap-4 px-1 pr-8">
      <h1 className="text-[14px] leading-[1.5] font-semibold text-strong">{loaded ? title : "\u00a0"}</h1>
      {report && <span className="text-[12px] text-muted-foreground">{report.scope ? SHOP.trade : `${SHOP.trade} ${report.stores.length} 店舗`}</span>}
      {asOf && <span className="text-[12px] font-semibold text-foreground">{dayLabel(asOf)} 時点</span>}
    </div>
  );
}

/** 前年比が、この幅以上動いたら「変わった」とみなす（ADR-0068。置いた値で、出典はない） */
const MOVED = 0.02;
/** まとめの文の行の上限（Shopify のホームの気づきと同じく 3 件まで） */
const MAX_LINES = 3;

/**
 * 会話のページの上の帯（docs/adr/0086-conversation-page.md）。最初の画面へ戻るボタンと、何のお店の・いつの時点のデータかと、追っている指標の数。
 * 数は、最初の画面と同じ読み込みを使う。値まで出すのは、前年比のある最初の指標（最初の画面の大きい指標）だけで、ほかは前年比だけ
 */
export function HomeStrip({ data, tracked, disabled, onHome }: { data: HomeData; tracked: HomeMetric[] | undefined; disabled: boolean; onHome: () => void }) {
  const { report, reorder } = data;
  const asOf = asOfDay(data);
  const metrics = report ? (tracked ?? []).flatMap((id) => METRICS.filter((metric) => metric.id === id)) : [];
  const lead = metrics.find((metric) => metric.growth);
  return (
    <div className={`home-strip ${BAR} pr-16`}>
      <Button type="button" variant="ghost" size="none" className={HOME_PILL} disabled={disabled} onClick={onHome}>
        <span aria-hidden="true">←</span>
        ホーム
      </Button>
      {report && (
        <span className="text-[12px] text-muted-foreground">
          {SHOP.name} {report.scope?.store_name ?? "全店舗"}
          {asOf && `・${dayLabel(asOf)} 時点`}
        </span>
      )}
      {report && metrics.length > 0 && (
        <ul aria-label="ホームの数字" className="ml-auto flex flex-wrap gap-2 text-[12px]">
          {metrics.map((metric) => {
            const value = metric.id === "risk" ? reorder && `高 ${formatAmount(reorder.high_risk)}${stockDay(reorder)}` : metric.value?.(report);
            const ratio = metric.growth?.(report);
            // 前年比のある指標は、最初の 1 つだけ値も出す
            const shown = ratio === undefined || metric === lead ? value : undefined;
            if (shown === undefined && ratio === undefined) return null;
            return (
              <li key={metric.id} className="flex items-baseline gap-1.5 rounded-full bg-card px-3 py-1 whitespace-nowrap">
                <span className="text-muted-foreground">{metric.label}</span>
                {shown !== undefined && (
                  <strong className="font-semibold text-strong tabular-nums">
                    {shown}
                    {metric.id !== "risk" && metric.unit && ` ${metric.unit}`}
                  </strong>
                )}
                {ratio !== undefined && <Growth ratio={ratio} />}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

/** 題の時点（売上の最後の日）と在庫の日が違うときに添える、いつの在庫か（docs/adr/0089-forecast-after-batch.md） */
const stockDay = (reorder: StockReorderResult) => (isStale(reorder) ? `（${dayLabel(reorder.as_of)} の在庫から）` : "");

/** まとめの 1 行。detail は文の下の内訳 */
type Line = { key: string; text: string; detail?: ReactNode };

/**
 * 追っている指標で、変わったことだけを、レポートの要点（docs/adr/0044-report-summary-line.md）と同じ型の文にし、いつの数かが分かるように月を付ける。
 * 売上が動いたときは、客数と客単価の前年比を下に添え、客数・客単価の行は出さない。金額と人数は、右の指標にあるので出さない（docs/adr/0070-home-grid.md）
 */
function digestLines(report: MonthlyReport, reorder: StockReorderResult | undefined, tracked: HomeMetric[]): Line[] {
  const { total } = report;
  const partial = partialDay(report.period) !== undefined;
  const changed = (id: HomeMetric, ratio?: number) => tracked.includes(id) && ratio !== undefined && Math.abs(ratio - 1) >= MOVED;
  const row = (id: "sales" | "customers" | "spend", ratio = 1): Line => ({ key: id, text: `${periodLabel(report.period)}の${metricName[id]}は${partial ? "、" : ""}${againstLastYear(report, ratio)}` });
  const lines: Line[] = [];
  if (changed("sales", total.sales_yoy)) {
    lines.push({
      ...row("sales", total.sales_yoy),
      detail: ([["customers", total.customers_yoy], ["spend", total.spend_yoy]] as const).map(
        ([id, ratio]) =>
          ratio !== undefined && (
            <span key={id}>
              {metricName[id]}{" "}
              <b className="font-semibold">
                <Growth ratio={ratio} words />
              </b>
            </span>
          ),
      ),
    });
  } else {
    if (changed("customers", total.customers_yoy)) lines.push(row("customers", total.customers_yoy));
    if (changed("spend", total.spend_yoy)) lines.push(row("spend", total.spend_yoy));
  }
  // 欠品リスクは、高の組があるとき、先に発注したい商品を名指しする（docs/adr/0082-home-priority-items.md）。もう切れている商品は、要対応に出る
  if (tracked.includes("risk") && reorder && reorder.top_risk.length > 0) {
    lines.push({
      key: "risk",
      text: `先に発注したい商品が ${reorder.top_risk.length} 件`,
      // 何の中の 3 件かは、下のボタンの名前で伝える。在庫の日が題の時点と違うときだけ、いつの在庫かを添える
      detail: isStale(reorder) ? <span>{dayLabel(reorder.as_of)} の在庫から</span> : undefined,
    });
  }
  return lines.slice(0, MAX_LINES);
}

/** 先に発注したい商品。押すと、その組の在庫の推移へ。急ぎは、言葉でなく発注の期限で伝える */
function PriorityItems({ rows }: { rows: StockReorderResult["top_risk"] }) {
  return (
    <ul aria-label="機会ロスの大きい商品">
      {rows.map((row) => (
        <li key={`${row.store_id}-${row.product_id}`}>
          <Link href={itemHref(row.store_id, row.product_id)} className="flex min-h-14 items-center justify-between gap-4 border-t border-border py-2 transition-colors hover:bg-muted">
            <span className="min-w-0">
              <span className="block truncate text-[14px] leading-[22px] text-foreground">{row.product_name}</span>
              <span className="block text-[12px] leading-5 text-muted-foreground">{row.store_name}</span>
            </span>
            <span className="text-right whitespace-nowrap tabular-nums">
              <span className="block text-[13px] leading-[22px] text-foreground">機会ロス {formatAmount(row.lost_sales)} 円</span>
              <span className="block text-[12px] leading-5 text-muted-foreground">
                残り {formatAmount(row.stock)} 個{row.order_by && `・発注の期限 ${dayLabel(row.order_by)}`}
              </span>
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

// 質問に進むボタン（枠は灰色、文字は標準の色。青は、ページへのリンクだけ）
const PILL_ASK = "flex min-h-10 shrink-0 items-center rounded-full border border-border bg-card px-4 text-[13px] font-medium text-foreground enabled:hover:bg-muted disabled:opacity-60";

/** まとめの高さの下限。売上の行と、商品 3 件の付いた在庫の行（どちらも質問の列つき）が収まる高さ。読み込みの前と後で同じにして、下の質問の欄を動かさない */
const DIGEST_HEIGHT = "min-h-[30.5rem]";

/** まとめの文 */
const DIGEST_TEXT = "text-[22px] leading-[1.35] font-semibold text-strong";

/** 売上の行が無いときの質問。「どの店舗で？」だけでは何のことか分からないので、質問の例を文のまま出す */
const FULL_ASKS = EXAMPLES.map((question) => ({ name: question, question }));

/** まとめと質問のカードの上半分の、まとめ。読んでいる間は場所だけを取り、月の集計が読めないときは質問の列だけ */
export function HomeDigest({ data, tracked, disabled, onSend }: { data: HomeData; tracked: Tracked; disabled: boolean; onSend: (question: string) => void }) {
  const { loaded, report, reorder } = data;
  if (loaded && !report) return <ExampleRow asks={FULL_ASKS} disabled={disabled} onSend={onSend} />;
  if (!report || !tracked) return <div className={DIGEST_HEIGHT} aria-hidden />;
  const month = periodLabel(report.period);
  const lines = digestLines(report, reorder, tracked);
  // 売上の質問の列は 1 つだけ。売上・客数・客単価の最初の行の下に置く。在庫の行の下には、その行の質問を置く（docs/adr/0081-ask-about-stockout-risk.md）
  const asked = lines[0]?.key !== "risk" ? lines[0]?.key : undefined;
  return (
    <section aria-labelledby="digest-title" className={`${DIGEST_HEIGHT} min-w-0`}>
      {/* 月は文に書く。見出しは、読み上げと見出しの移動のためだけに残す（docs/adr/0070-home-grid.md） */}
      <h2 id="digest-title" className="sr-only">
        まとめ {monthOnlyLabel(report.month)}
      </h2>
      <ul className="flex flex-col">
        {lines.length === 0 && <li className={`pb-4 ${DIGEST_TEXT}`}>{comparable(report, tracked) ? `${month}は、大きく変わった指標がありません。` : `前年 ${month}のデータがないので、比べられません。`}</li>}
        {lines.map((line) => (
          // 文 → 内訳 → ボタンの順に読む
          <li key={line.key} className="flex min-w-0 flex-col gap-3 border-border py-4 first:pt-0 not-last:border-b last:pb-0">
            <div className="flex flex-col gap-2">
              <span className={DIGEST_TEXT}>{line.text}</span>
              {line.detail && <span className="flex flex-wrap gap-x-5 gap-y-1 text-[13px] text-muted-foreground tabular-nums">{line.detail}</span>}
            </div>
            {line.key === asked && <ExampleRow asks={digestAsks(report, line.key === "sales")} disabled={disabled} onSend={onSend} />}
            {line.key === "risk" && reorder && (
              <>
                <PriorityItems rows={reorder.top_risk} />
                <ExampleRow label="欠品リスクの質問" asks={riskAsks(report.scope?.store_name)} link={riskLink(reorder.high_risk)} linkAt={1} disabled={disabled} onSend={onSend} />
              </>
            )}
          </li>
        ))}
      </ul>
      {!asked && (
        <div className="mt-3">
          <ExampleRow asks={FULL_ASKS} disabled={disabled} onSend={onSend} />
        </div>
      )}
    </section>
  );
}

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
  const { report, reorder, events } = data;
  // 発注点以下も、行事の足りない見込みも無ければ、要対応は出さない
  const low = reorder && reorder.total > 0 ? reorder : undefined;
  const due = events && events.rows.length > 0 ? events : undefined;
  const asOf = (low ?? due)?.as_of;
  const alerts = asOf && (
    <aside className={`home-aside ${CARD}`}>
      <ActionAlerts asOf={asOf} reorder={low} events={due} />
    </aside>
  );
  if (!report || !tracked) return alerts || null;

  const shown = tracked.map((id) => METRICS.find((m) => m.id === id)).filter((m): m is Metric => m !== undefined);
  // グラフに出す指標。選んでいないか、外したときは、線のある最初の 1 つ
  const chosen = shown.find((metric) => metric.line && metric.id === picked) ?? shown.find((metric) => metric.line);
  // 足す・外すで並びを覚える。覚えてある並びを読めていないときと、1 つだけのときは、外せない
  const drop = save && shown.length > 1 ? (metric: Metric) => save(shown.filter((m) => m !== metric).map((m) => m.id)) : undefined;
  return (
    <>
      <HomeMetrics report={report} reorder={reorder} save={save} drop={drop} shown={shown} chosen={chosen} onPick={setPicked} onAsk={onAsk} />
      {chosen && <HomeTrend report={report} metric={chosen} drop={drop} disabled={disabled} onSend={onSend} />}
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
function HomeTrend({ report, metric, drop, disabled, onSend }: { report: MonthlyReport; metric: Metric; drop?: (metric: Metric) => void; disabled: boolean; onSend: Ask }) {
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
        {metric.label}
        <span className="home-narrow">の推移</span>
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
          <button type="button" disabled={disabled} onClick={() => onSend(why.question)} className={PILL_ASK}>
            {why.name}
          </button>
        )}
        <Link href="/reports#sales" className={LINK}>
          レポートで見る
        </Link>
      </div>
      {drop && (
        <span className="home-wide">
          <DropButton label={metric.label} onDrop={() => drop(metric)} />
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
