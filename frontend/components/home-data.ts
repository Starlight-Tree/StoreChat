"use client";

import { useEffect, useRef, useState } from "react";
import type { EventDeadlineResult, HomeMetric, MonthlyReport, StockReorderResult } from "@/lib/api";
import { formatAmount, formatPercent, formatRounded, inMan, metricName } from "@/lib/format";
import type { ReportView } from "@/lib/report-summary";

/** 最初の画面（home-briefing.tsx・home-panels.tsx）と会話のページの帯が使う、数の読み込みと、追える指標の決まり */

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
 * 最初の画面を出したときに、月の集計・発注点・行事の発注の期限を読む。読めないもの（401 も）は undefined のまま。
 * 401 でもログイン画面へは移らない（質問の候補の読み込みと同じ。ログインの切れは、質問を送ったときに分かる。T-82）。
 */
export function useHomeData(round: number | undefined): HomeData {
  const [data, setData] = useState<HomeData>({ loaded: false });
  // round は、最初の画面を出している間の番号（会話のページでは undefined）。最初の画面に戻るたびに替わる。
  // 会話のページから開いたときも、上の帯に出すので、読めるまでは読む。そのあとは、最初の画面になるたびに読み直す
  useEffect(() => {
    if (round === undefined && data.loaded) return;
    const controller = new AbortController();
    void Promise.all([
      read<MonthlyReport>("/api/reports/monthly", controller.signal),
      read<StockReorderResult>("/api/inventory/reorder-points", controller.signal),
      read<EventDeadlineResult>("/api/inventory/event-deadlines", controller.signal),
    ]).then(([report, reorder, events]) => {
      if (!controller.signal.aborted) setData({ loaded: true, report, reorder, events });
    });
    return () => controller.abort();
  }, [round]);
  return data;
}

/** 数の時点。月の集計の最後の日。月の集計が読めないときは、発注点の在庫の日 */
export const asOfDay = ({ report, reorder }: HomeData) => report?.period.to ?? reorder?.as_of;

/** 月ごとの値。データのない月は、0 か undefined */
export type Series = { now: (number | undefined)[]; last: (number | undefined)[] };
export type Metric = {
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

/** 値があれば、決まった書き方にする */
const written = (format: (value: number) => string, value?: number) => (value === undefined ? undefined : format(value));

const rate = (part: number, whole: number) => (whole > 0 ? part / whole : undefined);

/** 追える指標（API の HomeMetric と同じ 6 つ）。線のある指標を押すと、推移のグラフがその指標に替わる。線の無い指標は、その指標のレポートの質問を入力欄に入れる。欠品リスクは、発注点の一覧へ */
export const METRICS: Metric[] = [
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

/** 指標の id の並びを、指標の並びにする */
export const metricsOf = (ids: HomeMetric[]) => ids.flatMap((id) => METRICS.filter((metric) => metric.id === id));

/** 覚えていない人の指標（API と同じ初めの 4 つ） */
const DEFAULT_METRICS: HomeMetric[] = ["sales", "customers", "spend", "risk"];
/** 追える指標の数の上限（API と同じ） */
export const MAX_METRICS = 4;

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
 * 最初の画面を出したときに、その人の追っている指標を読む。読めないときは、前に読めた並びか、初めの 4 つ。
 * 足す・外すと、すぐ画面を替えて、API に覚えさせる（端末をまたいで同じ）。一度も読めていないときは、save は undefined
 * （覚えてある並びを、初めの 4 つを元に上書きしないように、足す・外すを出さない）。
 * 覚えさせる要求は 1 つずつ送り、待つ間の変更は最後の 1 つにまとめる。最後の要求が失敗したら、覚えてある並びに戻す。
 * 読んでいる途中で足す・外すと、読み込みは中断する（変える前の並びが、あとから届いて上書きしないように）
 */
export function useTracked(round: number | undefined): [HomeMetric[] | undefined, ((next: HomeMetric[]) => void) | undefined] {
  const [tracked, setTracked] = useState<HomeMetric[]>();
  // API が覚えている並び。読めるまでは undefined
  const [stored, setStored] = useState<HomeMetric[]>();
  const reading = useRef<AbortController>(undefined);
  const waiting = useRef<HomeMetric[]>(undefined);
  const saving = useRef<Promise<void>>(undefined);
  // 会話のページから開いたときも、上の帯に出すので、読めるまでは読む
  useEffect(() => {
    if (round === undefined && tracked !== undefined) return;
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
  }, [round]);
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

export type Tracked = HomeMetric[] | undefined;
