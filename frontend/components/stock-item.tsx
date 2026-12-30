"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import type { StockTrendOrderDay, StockTrendResult } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { productPhoto } from "@/lib/product-photos";
import type { Account } from "@/lib/session";
import { REORDER_TAB } from "@/lib/stockout-risk";
import { PageShell } from "./app-shell";
import { NO_RISK, stateOf } from "./reorder";
import { Definition, Kpi, Kpis } from "./report-parts";
import { StaleStock } from "./stale-stock";
import { addDays, daysBetween, daysUntilStockout, TrendLegend } from "./stock-trend";
import { StockTrendChart } from "./stock-trend-chart";
import { StoreDataStatus, useStoreData } from "./store-data";

type Props = Account & {
  /** URL の店舗と商品の番号（形は、中継が確かめる） */
  storeId: string;
  productId: string;
};

const UNREADABLE = "在庫の推移を読めませんでした。少し待って、もう一度開いてください。";

/**
 * 在庫の推移のページ（docs/adr/0065-stock-trend.md）。店舗 × 商品の 1 組の在庫を、大きなグラフで見る。
 * 要対応・発注点・欠品の見込みの行から開く。左の欄はレポートと同じで、「在庫」を選んだ形で出す。
 * 過去の発注の日の発注点・安全在庫と、商品の写真は docs/adr/0091-past-order-points.md。
 */
export function StockItem({ storeId, productId, ...account }: Props) {
  const router = useRouter();
  // 403（ほかの店舗）も、API の文を出す
  const state = useStoreData<StockTrendResult>(`/api/inventory/stock-trend?${new URLSearchParams({ store_id: storeId, product_id: productId })}`, UNREADABLE, true);
  return (
    <PageShell
      {...account}
      page="reports"
      reportView="stock"
      onReportView={(view) => router.push(`/reports#${view}`)}
      sampleNote
      wide
    >
      {state.kind === "ready" ? <Body trend={state.result} /> : (
        <>
          <Breadcrumb />
          <h1 className="mt-1 text-[1.45rem] leading-[1.3] font-bold text-strong">在庫の推移</h1>
          <div className="mt-4">
            <StoreDataStatus state={state} />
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
 * 過去の発注の日の、在庫 ＋ 発注済みが、その次の入庫までに要る数に足りなかった回数の 1 文（グラフの 28 日の中だけを数える）。
 * ちょうど同じ数は、足りている。予測の残っていない発注の日があるときは、残っている回だけを数えたと分かる書き方にする。
 */
function OrderSummary({ orderDays, first, asOf }: { orderDays: StockTrendOrderDay[]; first: string; asOf: string }) {
  const shown = orderDays.filter((order) => order.day >= first);
  if (shown.length === 0) return null;
  const complete = orderDays.some((order) => order.day <= first)
    && orderDays.every((order, i) => (orderDays[i + 1] ? orderDays[i + 1]?.day === order.next_order_day : order.next_order_day > asOf));
  const short = shown.filter((order) => order.stock_with_on_order < order.reorder_point).length;
  const result = short === 0 ? "に不足なし" : short < shown.length ? `のうち ${short} 回で不足` : shown.length === 1 ? "で不足" : "すべてで不足";
  return (
    <p className="mb-2 text-[13px] text-body">
      {complete ? "直近 28 日は、" : "記録がある "}<strong className="font-semibold text-strong">{shown.length} 回の発注{result}</strong>
    </p>
  );
}

function Body({ trend }: { trend: StockTrendResult }) {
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
  const drawn = orderDays.filter((order) => order.day >= first); // 28 日の前の 1 回は、描かない
  const breakdown = trend.forecast_daily.length > 0 ? `見込み ${expected.toFixed(1)} ＋ 安全在庫 ${Math.max(0, reorder_point - expected).toFixed(1)}` : undefined;
  // 過去の発注の日も描くグラフは、切れる日を中に書く。欠品リスクの始まる日は、それと違うときだけ、題の下に書く
  const stockout = drawn.length > 0 && stock > 0 ? daysUntilStockout(stock, trend.forecast_daily, arrivals_daily) : undefined;
  const riskInChart = stockout !== undefined && trend.risk_from === addDays(as_of, stockout);
  const photo = productPhoto(trend.product_id);
  return (
    <div className="@container">
      <header className="flex items-center gap-3.5">
        {photo && <img data-product-photo src={photo} alt={`${product_name}の写真`} width={60} height={60} className="size-[60px] flex-none rounded-[10px] border border-border object-cover" />}
        <div className="min-w-0">
          <Breadcrumb />
          <h1 className="mt-1 text-[1.45rem] leading-[1.3] font-bold text-strong">{product_name} の在庫の推移</h1>
          <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[12px] text-muted-foreground">
            <span>{store_name}・{dayLabel(as_of)} {drawn.length > 0 ? "時点" : "の在庫と、その先の予測から"}</span>
            <span className={`flex items-center gap-1.5 font-semibold ${status?.out ? "text-destructive" : "text-body"}`}>
              <span className="inline-block size-2 rounded-full" style={{ background: status?.color ?? "var(--muted-foreground)" }} />
              {status?.long ?? NO_RISK}
            </span>
            {status?.detail && !riskInChart && <span>{status.detail}</span>}
            {below_reorder_point && drawn.length === 0 && <span className="font-semibold text-destructive">発注点以下</span>}
          </p>
        </div>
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
        <OrderSummary orderDays={orderDays} first={first} asOf={as_of} />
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
