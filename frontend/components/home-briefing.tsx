"use client";

import Link from "next/link";
import { memo, useEffect, useId, useRef, useState, type CSSProperties, type ReactNode } from "react";
import type { EventDeadlineResult, HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { dayLabel, formatAmount, formatGrowth, formatPercent, formatRounded, metricName, monthOnlyLabel, partialDay, periodLabel } from "@/lib/format";
import { againstLastYear, digestAsks, reportQuestion, whyAsk, type ReportView } from "@/lib/report-summary";
import { SHOP } from "@/lib/shop";
import { REORDER_TAB, riskAsks } from "@/lib/stockout-risk";
import { EXAMPLES } from "@/lib/suggestions";
import { ActionAlerts } from "./action-alerts";
import { CategoryShare } from "./category-share";
import { ExampleRow } from "./example-row";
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
  // 会話のページから開いたときも、上の帯に出すので、読めるまでは読む。そのあとは、最初の画面になるたびに読み直す
  useEffect(() => {
    if (!active && data.loaded) return;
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

/** 月ごとの値。データのない月は、0 か undefined */
type Series = { now: (number | undefined)[]; last: (number | undefined)[] };
type Metric = {
  id: HomeMetric;
  label: string;
  view: ReportView;
  value?: (r: MonthlyReport) => string | undefined;
  unit?: string;
  growth?: (r: MonthlyReport) => number | undefined;
  /** 前の年の同じ月（データが月の途中までの月は、同じ日まで）の値。前年比と同じ範囲の合計（推移の前の年の数は、今月の数がない店舗も入るので使わない） */
  lastYear?: (r: MonthlyReport) => string | undefined;
  line?: (r: MonthlyReport) => Series;
};

/** 円を万円に丸める */
const inMan = (yen: number) => formatAmount(Math.round(yen / 10000));

/** 値があれば、決まった書き方にする */
const written = (format: (value: number) => string, value?: number) => (value === undefined ? undefined : format(value));

const rate = (part: number, whole: number) => (whole > 0 ? part / whole : undefined);

/** 追える指標（API の HomeMetric と同じ 6 つ）。線のある指標を押すと、推移のグラフがその指標に替わる。線の無い指標は、その指標のレポートの質問を入力欄に入れる。欠品リスクは、発注点の一覧へ */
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
  // 欠品リスク（docs/adr/0067-stockout-risk.md・docs/adr/0069-stockout-terms.md）。数は発注点の一覧から（在庫が 1 以上の組だけ）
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

/** 覚えていない人の指標（API と同じ初めの 4 つ） */
const DEFAULT_METRICS: HomeMetric[] = ["sales", "customers", "spend", "risk"];
/** 前年比が、この幅以上動いたら「変わった」とみなす（ADR-0068。置いた値で、出典はない） */
const MOVED = 0.02;
/** まとめの文の行の上限（Shopify のホームの気づきと同じく 3 件まで） */
const MAX_LINES = 3;

/** 名指しする商品の数の上限（API の top_risk と同じ） */
const TOP_ITEMS = 3;

/** 追える指標の数の上限（API と同じ） */
const MAX_METRICS = 4;

/** 帯のボタン（最初の画面へ戻る） */
const STRIP_HOME =
  "flex min-h-9 shrink-0 items-center gap-1.5 rounded-full border border-primary bg-transparent px-3.5 text-[12px] font-semibold text-primary enabled:hover:bg-muted disabled:opacity-60";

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
    <div className="home-strip flex flex-none flex-wrap items-center gap-x-4 gap-y-2 border-b border-border-soft py-2.5 pr-16 pl-7">
      <Button type="button" variant="ghost" size="none" className={STRIP_HOME} disabled={disabled} onClick={onHome}>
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
              <li key={metric.id} className="flex items-baseline gap-1.5 rounded-full bg-card px-3 py-1.5 whitespace-nowrap">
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
  // 会話のページから開いたときも、上の帯に出すので、読めるまでは読む
  useEffect(() => {
    if (!active && tracked !== undefined) return;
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

/** 題の時点（売上の最後の日）と在庫の日が違うときに添える、いつの在庫か（docs/adr/0089-forecast-after-batch.md） */
const stockDay = (reorder: StockReorderResult) => (isStale(reorder) ? `（${dayLabel(reorder.as_of)} の在庫から）` : "");

/** 欠品リスクの件数。「高 2・中 5・低 9」 */
const riskCounts = ({ high_risk, medium_risk, low_risk }: StockReorderResult) =>
  `高 ${formatAmount(high_risk)}・中 ${formatAmount(medium_risk)}・低 ${formatAmount(low_risk)}`;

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
  // 欠品リスクは、高の組があるとき、先に手を打ちたい商品を名指しする（docs/adr/0082-home-priority-items.md）。もう切れている商品は、要対応に出る
  if (tracked.includes("risk") && reorder && reorder.top_risk.length > 0) {
    lines.push({
      key: "risk",
      text: `先に手を打ちたい商品が ${reorder.top_risk.length} 件`,
      detail: (
        <span>
          {reorder.high_risk < TOP_ITEMS ? "欠品リスクが高い商品のすべて" : `欠品リスクが高い ${formatAmount(reorder.high_risk)} 件のうち、機会ロスの大きい順`}
          {stockDay(reorder)}
        </span>
      ),
    });
  }
  return lines.slice(0, MAX_LINES);
}

/** 先に手を打ちたい商品。押すと、その組の在庫の推移へ。急ぎは、言葉でなく発注の期限で伝える */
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

type Tracked = HomeMetric[] | undefined;
type Ask = (question: string) => void;

// 質問に進むボタン（青い枠）
const PILL_ASK = "flex min-h-10 shrink-0 items-center rounded-full border border-primary bg-card px-4 text-[13px] font-medium text-primary enabled:hover:bg-muted disabled:opacity-60";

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
                <ExampleRow label="欠品リスクの質問" asks={riskAsks(reorder.high_risk, report.scope?.store_name)} link={{ name: `${formatAmount(reorder.high_risk)} 件を見る`, href: REORDER_TAB }} disabled={disabled} onSend={onSend} />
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

/** 指標 1 つの枠。選んだ指標には、枠の印を付ける */
const METRIC_CARD =
  "flex h-full w-full flex-col gap-1.5 rounded-lg border border-transparent bg-card px-4 pt-3.5 pb-3 text-left transition-colors hover:border-input aria-pressed:border-primary";
/** 指標の名前と、前年比など。右上の「外す」の分は空ける */
const METRIC_HEAD = "flex flex-wrap items-baseline justify-between gap-x-2 pr-5 text-[12px] text-muted-foreground";
const METRIC_VALUE = "home-metric-value text-[22px] leading-[1.35] font-semibold whitespace-nowrap text-strong tabular-nums";

/** 値と、そのすぐ右の前年比の札。前の年のデータがなければ「前年比 —」 */
function MetricValue({ metric, report }: { metric: Metric; report: MonthlyReport }) {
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
const DropButton = ({ label, onDrop }: { label: string; onDrop: () => void }) => (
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
