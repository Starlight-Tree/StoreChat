"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useEffectEvent, useState, type ReactNode } from "react";
import type { StockTrendOrderDay, StockTrendResult, StoreTrendsResult } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { productPhoto } from "@/lib/product-photos";
import type { Account } from "@/lib/session";
import { REORDER_TAB } from "@/lib/stockout-risk";
import { PageShell } from "./app-shell";
import { NO_RISK, stateOf } from "./reorder";
import { Definition, Kpi, Kpis, SELECT } from "./report-parts";
import { StaleStock } from "./stale-stock";
import { StockStores } from "./stock-stores";
import { addDays, daysBetween, daysUntilStockout, itemHref, recentOrders, TrendLegend } from "./stock-trend";
import { StockTrendChart } from "./stock-trend-chart";
import { StoreDataStatus, useStoreData } from "./store-data";

type Props = Account & {
  /** URL の店舗と商品の番号（形は、中継が確かめる） */
  storeId: string;
  productId: string;
};

const UNREADABLE = "在庫の推移を読めませんでした。少し待って、もう一度開いてください。";
const STORES_UNREADABLE = "店舗別の在庫を読めませんでした。少し待って、もう一度開いてください。";

/** 在庫の推移のページの URL の、店舗の番号 */
const storeIn = (pathname: string) => /^\/reports\/stock\/([^/]+)\/[^/]+$/.exec(pathname)?.[1];

/**
 * 在庫の推移のページ（docs/adr/0065-stock-trend.md）。店舗 × 商品の 1 組の在庫を、大きなグラフで見る。
 * 要対応・発注点・欠品の見込みの行から開く。左の欄はレポートと同じで、「在庫」を選んだ形で出す。
 * 過去の発注の日の発注点・安全在庫と、商品の写真は docs/adr/0091-past-order-points.md。
 * 店舗は、題の右の欄か「店舗別」の表で替えられる。全店舗の推移を先に読むので、替えるときは読み直さず、URL だけを替える（docs/adr/0092-stock-trend-stores.md）。
 */
export function StockItem({ storeId, productId, ...account }: Props) {
  const router = useRouter();
  // 店舗を替えたあとに、ほかのページから戻ってくると、storeId は替える前の店舗のままなので、URL を先に見る
  const pathname = usePathname();
  /** 1 組の推移を読む店舗と、見ている店舗 */
  const [opened, setOpened] = useState(() => storeIn(pathname) ?? storeId);
  const [selected, setSelected] = useState(opened);
  // 403（ほかの店舗）も、API の文を出す
  const state = useStoreData<StockTrendResult>(`/api/inventory/stock-trend?${new URLSearchParams({ store_id: opened, product_id: productId })}`, UNREADABLE, true);
  const all = useStoreData<StoreTrendsResult>(`/api/inventory/store-trends?${new URLSearchParams({ product_id: productId })}`, STORES_UNREADABLE);
  const trends = all.kind === "ready" ? all.result.stores : [];
  const trend = selected === opened ? (state.kind === "ready" ? state.result : undefined) : trends.find((item) => String(item.store_id) === selected);

  function show(id: string) {
    setSelected(id);
    if (!trends.some((item) => String(item.store_id) === id)) setOpened(id); // 全店舗の推移が無いときは、その 1 組を読む
  }
  function choose(id: number) {
    if (String(id) === selected) return;
    window.history.pushState(null, "", itemHref(id, Number(productId)));
    show(String(id));
  }
  // 「戻る」「進む」で、URL の店舗に合わせる。見張りは 1 度だけ付ける（描き直しのたびに付け直すと、Next.js が先に描き直したときに、外れて呼ばれない）
  const follow = useEffectEvent(() => {
    const id = storeIn(window.location.pathname);
    if (id) show(id);
  });
  useEffect(() => {
    const listener = () => follow();
    window.addEventListener("popstate", listener);
    return () => window.removeEventListener("popstate", listener);
  }, []);

  const picker = trends.length > 1 && (
    <select aria-label="店舗" className={`${SELECT} ml-auto flex-none self-end`} value={selected} onChange={(event) => choose(Number(event.target.value))}>
      {[...trends].sort((a, b) => a.store_id - b.store_id).map((item) => (
        <option key={item.store_id} value={item.store_id}>
          {item.store_name}
        </option>
      ))}
    </select>
  );
  return (
    <PageShell
      {...account}
      page="reports"
      reportView="stock"
      onReportView={(view) => router.push(`/reports#${view}`)}
      sampleNote
      wide
    >
      {trend ? (
        <>
          <Body trend={trend} picker={picker} />
          {/* 店長は、担当の店舗の 1 つだけなので、出さない。読み込み中は、何も出さない */}
          {(trends.length > 1 || all.kind === "problem") && (
            <section className="mt-6 border-t border-border pt-4">
              <h2 className="sr-only">店舗別</h2>
              {all.kind === "problem" ? (
                <StoreDataStatus state={all} />
              ) : (
                <StockStores
                  trends={trends}
                  selected={trend.store_id}
                  onSelect={(id) => {
                    choose(id);
                    window.scrollTo({ top: 0 }); // 替わった数字とグラフは、ページの上にある
                  }}
                />
              )}
            </section>
          )}
        </>
      ) : (
        <>
          <Breadcrumb />
          <h1 className="mt-1 text-[1.45rem] leading-[1.3] font-bold text-strong">在庫の推移</h1>
          <div className="mt-4">
            {state.kind !== "ready" && <StoreDataStatus state={state} />}
          </div>
        </>
      )}
    </PageShell>
  );
}

function Breadcrumb() {
  return (
    <nav aria-label="現在地" className="text-[12px] text-muted-foreground">
      <Link href="/reports#stock" className="text-primary underline-offset-2 hover:underline">在庫</Link>
      <span className="mx-1.5">›</span>
      <Link href={REORDER_TAB} className="text-primary underline-offset-2 hover:underline">発注点</Link>
    </nav>
  );
}

/**
 * 発注の数が足りていたか（過去の発注の日の、在庫 ＋ 発注済みが、次の発注が届くまでに要る数以上か）と、足りなかった回数の文。グラフの 28 日の中だけを数える。
 * ちょうど同じ数は、足りている。予測の残っていない発注の日があるときは、残っている回だけを数えたと分かる書き方にする。
 */
function OrderSummary({ orderDays, shown, first, asOf }: { orderDays: StockTrendOrderDay[]; shown: StockTrendOrderDay[]; first: string; asOf: string }) {
  if (shown.length === 0) return null;
  const complete = orderDays.some((order) => order.day <= first)
    && orderDays.every((order, i) => (orderDays[i + 1] ? orderDays[i + 1]?.day === order.next_order_day : order.next_order_day > asOf));
  const short = shown.filter((order) => order.stock_with_on_order < order.reorder_point).length;
  const every = shown.length === 1 ? "は" : "とも";
  const [verdict, times] =
    short === 0 ? ["発注の数は、足りています。", every]
    : short < shown.length ? ["発注の数が、足りない回があります。", `のうち ${short} 回は`]
    : [`発注の数が、${shown.length === 1 ? "" : "毎回"}足りていません。`, every];
  return (
    <p className="mb-2 text-[13px] text-body">
      <strong className="font-semibold text-strong">{verdict}</strong>
      {complete ? "直近 28 日の" : "記録がある"} {shown.length} 回{times}、次の発注が届くまでに要る数{short === 0 ? "がありました" : "より少なめでした"}。
    </p>
  );
}

/** 題の横の、状態の札（docs/adr/0069-stockout-terms.md の「2026-12-30 に直したこと」）。status が無ければ、欠品リスク 5% 未満 */
function StatusBadge({ status, detail }: { status: ReturnType<typeof stateOf>; detail?: string }) {
  const color = status?.color ?? "var(--muted-foreground)";
  const tint = (percent: number) => `color-mix(in srgb, ${color} ${percent}%, transparent)`;
  return (
    <span data-stock-status className="flex items-center gap-[7px] rounded-full border px-3 py-[3px] text-[14px] leading-5 font-semibold text-strong" style={{ borderColor: tint(45), background: tint(16) }}>
      <span className="inline-block size-2 flex-none rounded-full" style={{ background: color }} />
      <span>{status?.long ?? NO_RISK}</span>
      {detail && <span className="font-medium text-body">{detail}</span>}
    </span>
  );
}

/** 1 店舗の推移。picker は、題の右に置く、店舗を選ぶ欄 */
function Body({ trend, picker }: { trend: StockTrendResult; picker: ReactNode }) {
  const { as_of, store_name, product_name, stock, on_order, next_delivery, next_orderable_delivery, reorder_point, below_reorder_point, shortfall, lost_sales, arrivals_daily } = trend;
  // 発注点の表と同じ 1 つの状態（docs/adr/0069-stockout-terms.md）。列の名前が無いので、段階には「欠品リスク」を前に付ける
  const status = stateOf(trend);
  const days = daysBetween(as_of, next_orderable_delivery);
  // 届く日は、発注済みの数が最初に届く日（docs/adr/0066-order-lead-time.md）
  const arrivalIndex = arrivals_daily.findIndex((units) => units > 0);
  const arrival = on_order > 0 && arrivalIndex >= 0 ? `${dayLabel(addDays(as_of, arrivalIndex + 1))} に届く` : undefined;
  const lostUntil = dayLabel(addDays(next_orderable_delivery, -1));
  const deliveryNote = next_delivery === next_orderable_delivery ? `${days} 日後` : `${days} 日後・次の入庫は ${dayLabel(next_delivery)}`;
  // 発注点の内訳（docs/adr/0064-reorder-quantile.md）。安全在庫 = 発注点 − 売れる見込み
  const expected = trend.forecast_daily.reduce((sum, units) => sum + units, 0);
  const orderDays = trend.order_days ?? [];
  const first = addDays(as_of, -27);
  const drawn = recentOrders(trend);
  const breakdown = trend.forecast_daily.length > 0 ? `見込み ${expected.toFixed(1)} ＋ 安全在庫 ${Math.max(0, reorder_point - expected).toFixed(1)}` : undefined;
  // 過去の発注の日も描くグラフは、切れる日を中に書く。欠品リスクの始まる日は、それと違うときだけ、題の横の札に書く
  const stockout = drawn.length > 0 && stock > 0 ? daysUntilStockout(stock, trend.forecast_daily, arrivals_daily) : undefined;
  const riskInChart = stockout !== undefined && trend.risk_from === addDays(as_of, stockout);
  const photo = productPhoto(trend.product_id);
  return (
    <div className="@container">
      <header className="flex flex-wrap items-center gap-3.5">
        {photo && <img data-product-photo src={photo} alt={`${product_name}の写真`} width={60} height={60} className="size-[60px] flex-none rounded-[10px] border border-border object-cover" />}
        <div className="min-w-0">
          <Breadcrumb />
          <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1">
            <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">{product_name} の在庫の推移</h1>
            <StatusBadge status={status} detail={riskInChart ? undefined : status?.detail} />
          </div>
          <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[12px] text-muted-foreground">
            <span>{store_name}・{dayLabel(as_of)} {drawn.length > 0 ? "時点" : "の在庫と、その先の予測から"}</span>
            {below_reorder_point && drawn.length === 0 && <span className="font-semibold text-destructive">発注点以下</span>}
          </p>
        </div>
        {picker}
      </header>
      <StaleStock days={trend} className="mt-2" />
      <div className="mt-[1.1rem]">
        {drawn.length > 0 ? (
          <Kpis>
            <Kpi id="stock" label="今の在庫" value={String(stock)} unit="個" />
            {on_order > 0 && <Kpi id="on-order" label={`発注済み${arrival ? `（${arrival}）` : ""}`} value={String(on_order)} unit="個" />}
            <Kpi id="shortfall" label="不足の目安" value={below_reorder_point ? String(shortfall) : "—"} unit={below_reorder_point ? "個" : undefined} />
            <Kpi id="delivery" label="次に発注できる入庫" value={dayLabel(next_orderable_delivery)} />
            <Kpi id="lost" label="機会ロスの見込み" value={formatAmount(lost_sales)} unit="円" />
          </Kpis>
        ) : (
          <Kpis>
            <Kpi id="stock" label="今の在庫" value={String(stock)} unit="個" note={`${dayLabel(as_of)} の終わり`} />
            <Kpi id="on-order" label="発注済み" value={String(on_order)} unit="個" note={arrival ?? "届く予定なし"} />
            <Kpi id="reorder-point" label="発注点" value={reorder_point.toFixed(1)} unit="個" note={breakdown && `売れる${breakdown}`} />
            <Kpi id="shortfall" label="不足の目安" value={below_reorder_point ? String(shortfall) : "—"} unit={below_reorder_point ? "個" : undefined} note="発注点 − 在庫 − 発注済み" />
            <Kpi id="delivery" label="次に発注できる入庫" value={dayLabel(next_orderable_delivery)} note={deliveryNote} />
            <Kpi id="lost" label="機会ロスの見込み" value={formatAmount(lost_sales)} unit="円" note={`${lostUntil} までに足りない分`} />
          </Kpis>
        )}
      </div>
      <div className="mt-5">
        <OrderSummary orderDays={orderDays} shown={drawn} first={first} asOf={as_of} />
        {drawn.length === 0 && <TrendLegend historyDays={28} />}
        <StockTrendChart
          name={`${store_name}の${product_name}`}
          asOf={as_of}
          until={next_orderable_delivery}
          stock={stock}
          onOrder={on_order}
          history={trend.history}
          forecast={trend.forecast_daily}
          arrivals={arrivals_daily}
          reorderPoints={trend.reorder_point_daily}
          orderDays={drawn}
        />
      </div>
      {drawn.length > 0 ? (
        <Terms
          terms={[
            ["不足の目安", `次の入庫までに要る数 ${reorder_point.toFixed(1)}${breakdown ? `（${breakdown}）` : " "}− 在庫 ${stock} − 発注済み ${on_order}${below_reorder_point ? "" : "。足りているので「—」です"}`],
            ["機会ロスの見込み", `${lostUntil} までに足りない分の売上です。`],
            ["発注点", "在庫がこの線まで減ったら、発注の合図（翌日の見込み ＋ 安全在庫）。一覧の「発注点」は、次の入庫までに要る数です。"],
            ["安全在庫", "見込みより多く売れたときの備え。"],
          ]}
        />
      ) : (
        <Definition>
          発注点（日ごと）= その日の翌日から次に発注できる入庫の前の日までに、多めに売れたときの数（予測の合計に、日ごとの余裕の二乗和の平方根を足す）。入庫が近づくほど見る日が減るので、線は下がります。今日の値が、一覧の発注点です。点線（予測で引いた在庫。発注済みは届く日に足す）が線より下にある日は、発注点を下回っています。切れる日 = 届く日に発注済みを足しながら、今の在庫から予測を 1 日ずつ引いて、足りなくなる日。欠品中 = 今の在庫が 0。欠品リスク = 在庫が 1 以上の組で、次に発注できる入庫の前の日までに、在庫が 0 になる確率（予測と、多めに売れたときの数から）。高は 50% 以上、中は 20% 以上、低は 5% 以上。日付は、5% 以上になる最初の日。
        </Definition>
      )}
    </div>
  );
}

/** 過去の発注の日も描くときの、計算の式と言葉の説明。ふだんは畳む */
function Terms({ terms }: { terms: [string, string][] }) {
  return (
    <details className="mt-2 text-[12px] text-muted-foreground">
      <summary className="w-fit cursor-pointer py-1 hover:text-foreground">線と数字の見方</summary>
      <dl className="mt-1 grid gap-y-1">
        {terms.map(([term, text]) => (
          <div key={term} className="flex gap-x-3">
            <dt className="flex-none font-semibold text-body">{term}</dt>
            <dd>{text}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}
