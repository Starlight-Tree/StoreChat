"use client";

import Link from "next/link";
import { memo, useEffect, useRef, useState, type CSSProperties } from "react";
import type { EventDeadlineResult, HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount, formatGrowth, formatPercent, formatRounded, metricName, monthOnlyLabel } from "@/lib/format";
import { categoryQuestion, reportQuestion, type ReportView } from "@/lib/report-summary";
import { ActionAlerts, REORDER_TAB } from "./action-alerts";
import { BarList } from "./bar-list";
import { Growth, LINE_KEY } from "./report-parts";
import { METRICS as TREND_METRICS, TrendChart } from "./report-sales";

/**
 * 最初の画面の「まとめ」（docs/adr/0068-home-briefing.md。並びは docs/adr/0070-home-grid.md。ロードマップ 5-35）。
 * 題（だれの・いつまでのデータか）→ まとめと質問のカード（今日のまとめ。質問の欄は chat.tsx）→ 追っている指標 → 推移のグラフ（広い画面では、大きい指標を兼ねる）→ 要対応 → 店舗別の売上。
 * 店長には担当の店舗だけ（API がしぼる）。月の集計が読めないときは、質問の欄と要対応だけを出す。
 */

/** 最初の画面が読む数。月の集計・発注点・行事の発注の期限を、開くたびに 1 回ずつ読む（発注点は、要対応と共用） */
export type HomeData = { loaded: boolean; report?: MonthlyReport; reorder?: StockReorderResult; events?: EventDeadlineResult };

async function read<T>(url: string, signal: AbortSignal): Promise<T | undefined> {
  try {
    const response = await fetch(url, { cache: "no-store", signal });
    return response.ok ? ((await response.json()) as T) : undefined;
  } catch {
    return undefined;
  }
}

/**
 * active になったときに、月の集計・発注点・行事の発注の期限を読む。読めないもの（401 も）は undefined のまま。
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
      read<EventDeadlineResult>("/api/inventory/event-deadlines", controller.signal),
    ]).then(([report, reorder, events]) => {
      if (!controller.signal.aborted) setData({ loaded: true, report, reorder, events });
    });
    return () => controller.abort();
  }, [active]);
  return data;
}

/** 前の年の同じ月と比べられるか。追っている売上・客数・客単価のどれも、前の年のデータがなければ、比べられない */
function comparable(report: MonthlyReport, tracked: HomeMetric[]): boolean {
  const growths = METRICS.filter((metric) => metric.growth && tracked.includes(metric.id)).map((metric) => metric.growth?.(report));
  return growths.length === 0 || growths.some((ratio) => ratio !== undefined);
}

/** 空の画面の題。だれの・いつまでのデータか・何と比べているか。右上のガイドのアイコンと同じ高さに置く。月の集計が読めないときは「まとめ」だけ */
export function HomeTitle({ data, tracked }: { data: HomeData; tracked: Tracked }) {
  const { loaded, report, reorder } = data;
  const title = report ? (report.scope?.store_name ?? "全店舗") : "まとめ";
  const notes = [
    reorder && `${dayLabel(reorder.as_of)} までのデータ`,
    report && tracked && comparable(report, tracked) && `前の年の ${monthOnlyLabel(report.month)}と比較`,
  ].filter(Boolean);
  return (
    <div className="home-title flex min-h-7 items-center gap-4 px-1 pr-8">
      <h1 className="text-[15px] leading-[1.5] font-semibold text-strong">{loaded ? title : "\u00a0"}</h1>
      <span className="text-[13px] text-muted-foreground">{notes.join("・")}</span>
    </div>
  );
}

/** 月ごとの値。データのない月は、0 か undefined */
type Series = { now: (number | undefined)[]; last: (number | undefined)[] };
type Metric = {
  id: HomeMetric;
  label: string;
  view: ReportView;
  value?: (r: MonthlyReport) => string | undefined;
  unit?: string;
  growth?: (r: MonthlyReport) => number | undefined;
  /** 前の年の同じ月の値。前年比と同じ範囲の合計（推移の前の年の数は、今月の数がない店舗も入るので使わない） */
  lastYear?: (r: MonthlyReport) => string | undefined;
  line?: (r: MonthlyReport) => Series;
};

/** 円を万円に丸める */
const inMan = (yen: number) => formatAmount(Math.round(yen / 10000));

/** 値があれば、決まった書き方にする */
const written = (format: (value: number) => string, value?: number) => (value === undefined ? undefined : format(value));

const rate = (part: number, whole: number) => (whole > 0 ? part / whole : undefined);

/** 追える指標（API の HomeMetric と同じ 6 つ）。線のある指標を押すと、推移のグラフがその指標に替わる。線の無い指標は、その指標のレポートの質問を入力欄に入れる。切れるおそれは、発注点の一覧へ */
const METRICS: Metric[] = [
  {
    id: "sales", label: metricName.sales, view: "sales", unit: "万円",
    value: (r) => inMan(r.total.sales), growth: (r) => r.total.sales_yoy, lastYear: (r) => written(inMan, r.total.sales_last_year),
    line: (r) => ({ now: r.trend.map((t) => t.sales), last: r.trend.map((t) => t.sales_last_year) }),
  },
  {
    id: "customers", label: metricName.customers, view: "sales", unit: "人",
    value: (r) => formatAmount(r.total.customers), growth: (r) => r.total.customers_yoy, lastYear: (r) => written(formatAmount, r.total.customers_last_year),
    line: (r) => ({ now: r.trend.map((t) => t.customers), last: r.trend.map((t) => t.customers_last_year) }),
  },
  {
    id: "spend", label: metricName.spend, view: "sales", unit: "円",
    value: (r) => written(formatRounded, r.total.spend), growth: (r) => r.total.spend_yoy, lastYear: (r) => written(formatRounded, r.total.spend_last_year),
    line: (r) => ({ now: r.trend.map((t) => t.spend), last: r.trend.map((t) => t.spend_last_year) }),
  },
  // 切れるおそれ（docs/adr/0067-stockout-risk.md・docs/adr/0069-stockout-terms.md）。数は発注点の一覧から（在庫が 1 以上の組だけ）
  { id: "risk", label: metricName.risk, view: "stock" },
  {
    id: "stockout", label: metricName.stockout, view: "stock",
    value: (r) => {
      const found = r.total.stockout_rate ?? rate(r.total.stockout_item_days, r.total.item_days);
      return found === undefined ? undefined : formatPercent(found, 2);
    },
  },
  {
    id: "repeat", label: metricName.repeat, view: "members",
    value: (r) => {
      const found = r.total.repeat_rate ?? rate(r.total.repeat_members, r.total.visiting_members);
      return found === undefined ? undefined : formatPercent(found);
    },
  },
];

/** 12 か月の小さな線。今年は実線、前年は点線（凡例は、下の推移のグラフにある）。データのない月では、線を切る。幅も高さも、置いた所いっぱいに伸ばす */
function Spark({ now, last }: Series) {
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
  return (
    <svg viewBox="0 0 120 32" preserveAspectRatio="none" className="home-spark mt-auto h-8 w-full" aria-hidden>
      {runs(last).map((points) => (
        <polyline key={points} points={points} fill="none" stroke="var(--muted-foreground)" strokeWidth="1.2" strokeDasharray="3 3" opacity="0.7" vectorEffect="non-scaling-stroke" />
      ))}
      {runs(now).map((points) => (
        <polyline key={points} points={points} fill="none" stroke="var(--primary)" strokeWidth="1.8" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
      ))}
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

/** 指標の並びを覚えさせる。できたら true */
async function saveMetrics(metrics: HomeMetric[]): Promise<boolean> {
  try {
    const response = await fetch("/api/home-metrics", { method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ metrics }) });
    return response.ok;
  } catch {
    return false;
  }
}

/**
 * active になったときに、その人の追っている指標を読む。読めないときは、前に読めた並びか、初めの 4 つ。
 * 足す・外すと、すぐ画面を替えて、API に覚えさせる（端末をまたいで同じ）。一度も読めていないときは、save は undefined
 * （覚えてある並びを、初めの 4 つを元に上書きしないように、足す・外すを出さない）。
 * 覚えさせる要求は 1 つずつ送り、待つ間の変更は最後の 1 つにまとめる。最後の要求が失敗したら、覚えてある並びに戻す。
 * 読んでいる途中で足す・外すと、読み込みは中断する（変える前の並びが、あとから届いて上書きしないように）
 */
export function useTracked(active: boolean): [HomeMetric[] | undefined, ((next: HomeMetric[]) => void) | undefined] {
  const [tracked, setTracked] = useState<HomeMetric[]>();
  // API が覚えている並び。読めるまでは undefined
  const [stored, setStored] = useState<HomeMetric[]>();
  const reading = useRef<AbortController>(undefined);
  const waiting = useRef<HomeMetric[]>(undefined);
  const saving = useRef<Promise<void>>(undefined);
  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    reading.current = controller;
    void (async () => {
      // 覚えさせている途中なら、終わってから読む（変える前の並びを読まないように）
      await saving.current;
      if (controller.signal.aborted) return;
      const found = await read<{ metrics: HomeMetric[] }>("/api/home-metrics", controller.signal);
      if (controller.signal.aborted) return;
      const known = found?.metrics.filter((id) => METRICS.some((m) => m.id === id));
      if (known) setStored(known);
      setTracked((current) => known ?? current ?? DEFAULT_METRICS);
    })();
    return () => controller.abort();
  }, [active]);
  async function flush(last: HomeMetric[]) {
    while (waiting.current) {
      const next = waiting.current;
      waiting.current = undefined;
      if (await saveMetrics(next)) {
        last = next;
        setStored(next);
      } else if (!waiting.current) setTracked(last);
    }
    saving.current = undefined;
  }
  function save(next: HomeMetric[]) {
    reading.current?.abort();
    setTracked(next);
    waiting.current = next;
    saving.current ??= flush(stored!);
  }
  return [tracked, stored && save];
}

/** 「12.0% 少ない」の形 */
function moved(ratio: number): string {
  const text = formatGrowth(ratio);
  return `${text.slice(1)} ${text.startsWith("+") ? "多い" : "少ない"}`;
}

/** 根拠の 1 つ。「客数 92,577 人（前の年 95,880 人）」。前の年の値がなければ、今の値だけ。値がなければ、なし */
function fact(id: HomeMetric, report: MonthlyReport): string | undefined {
  const metric = METRICS.find((m) => m.id === id);
  const now = metric?.value?.(report);
  if (!metric || now === undefined) return undefined;
  const before = metric.lastYear?.(report);
  return `${metric.label} ${now} ${metric.unit}${before === undefined ? "" : `（前の年 ${before} ${metric.unit}）`}`;
}

/** 切れるおそれの件数。「高 2・中 5・低 9」 */
const riskCounts = ({ high_risk, medium_risk, low_risk }: StockReorderResult) =>
  `高 ${formatAmount(high_risk)}・中 ${formatAmount(medium_risk)}・低 ${formatAmount(low_risk)}`;

/** まとめの 1 行。facts は根拠の 1 行、asks は質問のボタン（押すと入力欄に入る）、href は「一覧を見る」の行き先 */
type Line = { key: string; text: string; facts: string; asks?: { name: string; question: string }[]; href?: string };

/** 追っている指標で、変わったことだけを、決まった型の文にする。売上が動いたときは、客数と客単価のどちらが動いたかを添え、客数・客単価の行は出さない */
function digestLines(report: MonthlyReport, reorder: StockReorderResult | undefined, tracked: HomeMetric[]): Line[] {
  const { total } = report;
  const movedBy = (ratio?: number) => (ratio !== undefined && Math.abs(ratio - 1) >= MOVED ? ratio : undefined);
  const asks = [
    { name: "なぜ？", question: reportQuestion("sales", report) },
    { name: "どのカテゴリで？", question: categoryQuestion(report) },
  ];
  const facts = (...ids: HomeMetric[]) => ids.map((id) => fact(id, report)).filter(Boolean).join("・");
  const lines: Line[] = [];
  const sales = tracked.includes("sales") ? movedBy(total.sales_yoy) : undefined;
  if (sales !== undefined) {
    const customers = movedBy(total.customers_yoy);
    const spend = movedBy(total.spend_yoy);
    const causes = [
      customers !== undefined && { id: "customers" as const, text: `客数が${customers > 1 ? "増えた" : "減った"}` },
      spend !== undefined && { id: "spend" as const, text: `客単価が${spend > 1 ? "上がった" : "下がった"}` },
    ].filter((cause) => cause !== false);
    lines.push({
      key: "sales",
      text: `売上が前の年より ${moved(sales)}。${causes.length ? `${causes.map((cause) => cause.text).join("・")}。` : ""}`,
      facts: facts("sales", ...causes.map((cause) => cause.id)),
      asks,
    });
  } else {
    for (const [id, subject, ratio] of [["customers", "客数", total.customers_yoy], ["spend", "客単価", total.spend_yoy]] as const) {
      const found = tracked.includes(id) ? movedBy(ratio) : undefined;
      if (found !== undefined) lines.push({ key: id, text: `${subject}が前の年より ${moved(found)}。`, facts: facts(id), asks });
    }
  }
  // 切れるおそれは、高の組があるとき（docs/adr/0069-stockout-terms.md）。要対応の「切れるおそれが高い」と同じ数。行き先は発注点の一覧
  if (tracked.includes("risk") && reorder && reorder.high_risk > 0) {
    lines.push({
      key: "risk",
      text: `切れるおそれが高い商品が ${formatAmount(reorder.high_risk)} 件ある。`,
      facts: `${dayLabel(reorder.as_of)} の在庫から。欠品中 ${formatAmount(reorder.out_of_stock)} 件とは別に、${riskCounts(reorder)}`,
      href: REORDER_TAB,
    });
  }
  return lines.slice(0, MAX_LINES);
}

type Tracked = HomeMetric[] | undefined;
type Ask = (question: string) => void;

// 質問に進むボタン（青い枠）と、ほかのボタン・リンク（灰の枠）
const PILL = "flex min-h-10 shrink-0 items-center rounded-full border bg-card px-4 text-[14px]";
const PILL_ASK = `${PILL} border-primary font-medium text-primary hover:bg-muted`;
const PILL_PLAIN = `${PILL} border-border text-foreground hover:bg-muted`;

/** まとめの高さの下限。2 行（売上と、切れるおそれ）が収まる高さ。読み込みの前と後で同じにして、下の質問の欄を動かさない */
const DIGEST_HEIGHT = "min-h-[13.5rem]";

/** まとめと質問のカードの上半分の、今日のまとめ。読んでいる間は場所だけを取り、月の集計が読めないときは出さない */
export function HomeDigest({ data, tracked, onAsk }: { data: HomeData; tracked: Tracked; onAsk: Ask }) {
  const { loaded, report, reorder } = data;
  if (loaded && !report) return null;
  if (!report || !tracked) return <div className={DIGEST_HEIGHT} aria-hidden />;
  const month = monthOnlyLabel(report.month);
  const lines = digestLines(report, reorder, tracked);
  return (
    <section aria-labelledby="digest-title" className={`${DIGEST_HEIGHT} min-w-0 text-[14px] text-body`}>
      <h2 id="digest-title" className="text-[13px] font-medium">
        今日のまとめ
      </h2>
      <ul className="mt-3.5 flex flex-col gap-4">
        {lines.length === 0 && <li className="text-[22px] leading-[1.45] font-semibold text-strong">{comparable(report, tracked) ? "大きく変わった指標は、ありません。" : `前の年の ${month} のデータがないので、比べられません。`}</li>}
        {lines.map((line) => (
          // 文 → 根拠 → ボタンの順に読む。カードに幅があれば、ボタンは文の右に置く
          <li key={line.key} className="grid items-center gap-x-4 gap-y-1.5 @min-[34rem]:grid-cols-[minmax(0,1fr)_auto]">
            <span className="text-[22px] leading-[1.45] font-semibold text-strong">
              {/* 折り返すときは、文の切れ目で */}
              {line.text.split(/(?<=。)/).map((sentence) => (
                <span key={sentence} className="inline-block">
                  {sentence}
                </span>
              ))}
            </span>
            <span className="text-[13px] tabular-nums @min-[34rem]:col-span-2 @min-[34rem]:row-start-2">{line.facts}</span>
            <span className="flex flex-wrap gap-2 @min-[34rem]:col-start-2 @min-[34rem]:row-start-1">
              {line.asks?.map(({ name, question }, i) => (
                <button key={name} type="button" onClick={() => onAsk(question)} className={i === 0 ? PILL_ASK : PILL_PLAIN}>
                  {name}
                </button>
              ))}
              {line.href && (
                <Link href={line.href} className={PILL_PLAIN}>
                  一覧を見る
                </Link>
              )}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** 格子の 1 区画。枠の線は引かず、地の濃淡で分ける（docs/adr/0070-home-grid.md） */
const CARD = "min-w-0 rounded-lg bg-card p-5 text-[14px]";
const CARD_TITLE = "text-[17px] font-semibold text-strong";
/** 文の中や見出しの横のリンク。色だけでなく下線でも分ける（WCAG 1.4.1） */
const LINK = "text-primary underline underline-offset-[3px] hover:decoration-2";

/**
 * カードの下の、追っている指標・推移のグラフ・要対応・店舗別の売上（店長はカテゴリ別）。
 * それぞれ、最初の画面の格子（globals.css の .home-grid）の 1 区画。狭い画面では、この順に 1 列で並ぶ。
 * 月の集計が読めないときは要対応だけを、要対応（docs/adr/0063-action-alerts.md）が無いときはその区画を除いて出す。
 */
export function HomePanels({ data, tracked, save, onAsk }: { data: HomeData; tracked: Tracked; save?: (next: HomeMetric[]) => void; onAsk: Ask }) {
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
      {chosen && <HomeTrend report={report} metric={chosen} drop={drop} onAsk={onAsk} />}
      {alerts}
      <Ranking report={report} />
    </>
  );
}

/**
 * 選んだ指標の、12 か月の推移。本文の欄が 1280px 以上のときは、大きい指標を兼ねて右上に置き、値と前の年の値も出す（.home-wide）。
 * それより狭いときは、値は上の指標の並びにあるので、グラフだけを出す（globals.css）
 */
function HomeTrend({ report, metric, drop, onAsk }: { report: MonthlyReport; metric: Metric; drop?: (metric: Metric) => void; onAsk: Ask }) {
  const trend = TREND_METRICS.find((item) => item.id === metric.id);
  const before = metric.lastYear?.(report);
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
          <span className={`ml-auto text-[13px] text-muted-foreground tabular-nums ${LINE_KEY} before:border-dashed before:border-muted-foreground`}>
            前の年の {monthOnlyLabel(report.month)}は {before} {metric.unit}
          </span>
        )}
      </div>
      <TrendChart points={report.trend} metric={trend} home />
      <div className="home-trend-actions mt-4 flex items-center gap-4">
        <button type="button" onClick={() => onAsk(reportQuestion("sales", report))} className={PILL_ASK}>
          なぜ？
        </button>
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

/** 最新の月の売上の横棒。大きい順に 10 件まで。本部が全店舗を見るときは店舗別、店長にはカテゴリ別。質問を打つ間は描き直さない（memo） */
const Ranking = memo(function Ranking({ report }: { report: MonthlyReport }) {
  const title = report.scope ? "カテゴリ別の売上" : "店舗別の売上";
  const items = report.scope
    ? report.categories.map((item) => ({ label: item.category_name, value: item.sales }))
    : report.stores.map((item) => ({ label: item.store_name, value: item.figures.sales }));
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
        <span className="text-[13px] text-muted-foreground">{monthOnlyLabel(report.month)}</span>
        <Link href="/reports#sales" className={`ml-auto ${LINK}`}>
          レポートで見る
        </Link>
      </div>
      <BarList name={`${title}の棒グラフ`} bars={bars} slim />
    </section>
  );
});

/** 指標 1 つの枠。選んだ指標には、枠の印を付ける */
const METRIC_CARD =
  "flex h-full w-full flex-col gap-1.5 rounded-lg border border-transparent bg-card px-4 pt-3.5 pb-3 text-left transition-colors hover:border-input aria-pressed:border-primary";
/** 指標の名前と、前年比など。右上の「外す」の分は空ける */
const METRIC_HEAD = "flex flex-wrap items-baseline justify-between gap-x-2 pr-5 text-[13px] text-muted-foreground";
const METRIC_VALUE = "home-metric-value text-[24px] leading-[1.35] font-semibold whitespace-nowrap text-strong tabular-nums";

/** 値と、そのすぐ右の前年比の札。前の年のデータがなければ「前年比 —」 */
function MetricValue({ metric, report }: { metric: Metric; report: MonthlyReport }) {
  const value = metric.value?.(report);
  const ratio = metric.growth?.(report);
  const tint = formatGrowth(ratio).startsWith("+") ? "bg-up/8" : formatGrowth(ratio).startsWith("-") ? "bg-down/8" : "bg-muted";
  return (
    <>
      <span className={METRIC_VALUE}>
        {value ?? "—"}
        {value && metric.unit && <small className="ml-[3px] text-[13px] font-medium text-muted-foreground">{metric.unit}</small>}
      </span>
      {metric.growth &&
        (ratio === undefined ? (
          <span className="text-[13px] text-muted-foreground">前年比 —</span>
        ) : (
          <span className={`rounded-full px-2 text-[12.5px] leading-[22px] font-semibold tabular-nums ${tint}`}>
            <span className="sr-only">前年比 </span>
            <Growth ratio={ratio} />
          </span>
        ))}
    </>
  );
}

/** 指標を外すボタン。カーソルを当てるか、キーボードで移ると見える */
const DropButton = ({ label, onDrop }: { label: string; onDrop: () => void }) => (
  <button
    type="button"
    onClick={onDrop}
    aria-label={`${label}を外す`}
    className="absolute top-1.5 right-1.5 flex size-6 items-center justify-center rounded text-[12px] text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-border focus-visible:opacity-100"
  >
    ×
  </button>
);

/** 追っている指標。足す・外す・グラフに出す。グラフに出している指標（.home-metric-lead）は、本文の欄が 1280px 以上のときは、推移のグラフが大きい指標として出すので、並びには出さない（globals.css） */
function HomeMetrics({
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
  const month = monthOnlyLabel(report.month);
  const rest = METRICS.filter((metric) => !shown.includes(metric));
  const full = shown.length >= MAX_METRICS;
  // 列の数。--all は全部を並べるとき、--small はグラフに出している指標を除いて並べるとき
  const columns = { "--all": shown.length, "--small": Math.max(shown.length - (chosen ? 1 : 0), 1) } as CSSProperties;
  return (
    <section aria-labelledby="cards-title" className="home-metrics min-w-0 text-[14px]">
      <div className="home-metrics-head flex min-h-7 items-center gap-3 px-1">
        <h2 id="cards-title" className="text-[13px] font-medium text-muted-foreground">
          追っている指標
        </h2>
        <span className="text-[13px] text-muted-foreground">{month}</span>
        <div className="relative ml-auto">
          <button
            type="button"
            aria-haspopup="menu"
            aria-expanded={picking}
            onClick={() => setPicking(!picking)}
            disabled={rest.length === 0 || full || !save}
            title={!save ? "指標を読めませんでした。画面を開き直すと、変えられます" : full ? `${MAX_METRICS} つまで。外してから足せます` : undefined}
            className="rounded-md px-1 py-1 text-[13px] text-primary hover:bg-muted disabled:text-muted-foreground"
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

/** 切れるおそれ。数は発注点の一覧から（docs/adr/0069-stockout-terms.md）。押すと一覧へ */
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
        {reorder && <span className="text-[17px] font-medium text-body">中 {formatAmount(medium)}</span>}
      </span>
      <span className="mt-auto flex h-1.5 gap-[2px] overflow-hidden" aria-hidden>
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
