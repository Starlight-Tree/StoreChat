"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import type { StockTrendResult } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { REORDER_TAB } from "./action-alerts";
import { AppShell } from "./app-shell";
import { NO_RISK, stateOf } from "./reorder";
import { Definition, Kpi, Kpis } from "./report-parts";
import { SampleNote } from "./sample-note";
import { addDays, daysBetween, TrendLegend } from "./stock-trend";
import { StockTrendChart } from "./stock-trend-chart";
import { StoreDataStatus, type StoreDataState } from "./store-data";

type Props = {
  email?: string;
  displayName?: string;
  canRename?: boolean;
  canSeeUsage?: boolean;
  /** URL の店舗と商品の番号（形は、中継が確かめる） */
  storeId: string;
  productId: string;
};

const UNREADABLE = "在庫の推移を読めませんでした。少し待って、もう一度開いてください。";

/**
 * 在庫の推移を、中継（/api/inventory/stock-trend）から読む。401 はログイン画面へ移る。
 * 403（ほかの店舗）と 404（組がない・出せない）は、API の文を出す。ほかは unreadable。
 */
function useStockTrend(storeId: string, productId: string): StoreDataState<StockTrendResult> {
  const [state, setState] = useState<StoreDataState<StockTrendResult>>({ kind: "loading" });
  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    const query = new URLSearchParams({ store_id: storeId, product_id: productId });
    fetch(`/api/inventory/stock-trend?${query}`, { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.status === 401) {
          window.location.replace("/login");
          return;
        }
        if (response.ok) {
          setState({ kind: "ready", result: (await response.json()) as StockTrendResult });
          return;
        }
        const body = (await response.json().catch(() => undefined)) as { message?: string } | undefined;
        const fromApi = (response.status === 403 || response.status === 404) && body?.message;
        setState({ kind: "problem", message: fromApi || UNREADABLE });
      })
      .catch(() => {
        if (!controller.signal.aborted) setState({ kind: "problem", message: UNREADABLE });
      });
    return () => controller.abort();
  }, [storeId, productId]);
  return state;
}

/**
 * 在庫の推移のページ（docs/adr/0065-stock-trend.md）。店舗 × 商品の 1 組の在庫を、大きなグラフで見る。
 * 要対応・発注点・欠品の見込みの行から開く。左の欄はレポートと同じで、「在庫」を選んだ形で出す。
 */
export function StockItem({ email, displayName, canRename, canSeeUsage, storeId, productId }: Props) {
  const router = useRouter();
  const state = useStockTrend(storeId, productId);
  return (
    <AppShell
      email={email}
      displayName={displayName}
      canRename={canRename}
      canSeeUsage={canSeeUsage}
      page="reports"
      reportView="stock"
      onReportView={(view) => router.push(`/reports#${view}`)}
      ready
      busy={false}
      onNew={() => router.push("/")}
      onOpen={(id) => router.push(`/?c=${id}`)}
    >
      <main className="flex min-w-0 flex-1 flex-col px-8 pt-6 max-md:px-4">
        <div className="mx-auto w-full max-w-[66rem] flex-1 pb-4">
          <nav aria-label="現在地" className="text-[13px] text-muted-foreground">
            <Link href="/reports#stock" className="text-primary underline-offset-2 hover:underline">在庫</Link>
            <span className="mx-1.5">›</span>
            <Link href={REORDER_TAB} className="text-primary underline-offset-2 hover:underline">発注点</Link>
          </nav>
          {state.kind === "ready" ? <Body trend={state.result} /> : (
            <>
              <h1 className="mt-1 text-[1.45rem] leading-[1.3] font-bold text-strong">在庫の推移</h1>
              <div className="mt-4">
                <StoreDataStatus state={state} />
              </div>
            </>
          )}
        </div>
        <SampleNote className="sticky bottom-0 z-10 -mx-8 mt-auto bg-background pt-1.5 pb-2.5 max-md:-mx-4" />
      </main>
    </AppShell>
  );
}

function Body({ trend }: { trend: StockTrendResult }) {
  const { as_of, store_name, product_name, stock, on_order, next_delivery, next_orderable_delivery, reorder_point, below_reorder_point, shortfall, lost_sales, arrivals_daily } = trend;
  // 発注点の表と同じ 1 つの状態（docs/adr/0069-stockout-terms.md）。列の名前が無いので、段階には「切れるおそれ」を前に付ける
  const status = stateOf(trend);
  const days = daysBetween(as_of, next_orderable_delivery);
  // 届く日は、発注済みの数が最初に届く日（docs/adr/0066-order-lead-time.md）
  const arrivalIndex = arrivals_daily.findIndex((units) => units > 0);
  const arrivalNote = on_order > 0 && arrivalIndex >= 0 ? `${dayLabel(addDays(as_of, arrivalIndex + 1))} に届く` : "届く予定なし";
  const deliveryNote = next_delivery === next_orderable_delivery ? `${days} 日後` : `${days} 日後・次の入庫は ${dayLabel(next_delivery)}`;
  return (
    <>
      <h1 className="mt-1 text-[1.45rem] leading-[1.3] font-bold text-strong">{product_name} の在庫の推移</h1>
      <p className="mt-0.5 flex flex-wrap items-center gap-x-2 text-[13px] text-muted-foreground">
        <span>{store_name}・{dayLabel(as_of)} の在庫と、その先の予測から</span>
        <span className={`flex items-center gap-1.5 font-semibold ${status?.out ? "text-destructive" : "text-body"}`}>
          <span className="inline-block size-2 rounded-full" style={{ background: status?.color ?? "var(--muted-foreground)" }} />
          {status?.long ?? NO_RISK}
        </span>
        {status?.detail && <span>{status.detail}</span>}
        {below_reorder_point && <span className="font-semibold text-destructive">発注点以下</span>}
      </p>
      <div className="mt-[1.1rem]">
        <Kpis>
          <Kpi id="stock" label="今の在庫" value={String(stock)} unit="個" note={`${dayLabel(as_of)} の終わり`} />
          <Kpi id="on-order" label="発注済み" value={String(on_order)} unit="個" note={arrivalNote} />
          <Kpi id="reorder-point" label="発注点" value={reorder_point.toFixed(1)} unit="個" note="今日。次に発注できる入庫の前の日まで" />
          <Kpi id="shortfall" label="不足の目安" value={below_reorder_point ? String(shortfall) : "—"} unit={below_reorder_point ? "個" : undefined} note="発注点 − 今の在庫 − 発注済み" />
          <Kpi id="delivery" label="次に発注できる入庫" value={dayLabel(next_orderable_delivery)} note={deliveryNote} />
          <Kpi id="lost" label="失う売上の見込み" value={lost_sales.toLocaleString("ja-JP")} unit="円" note="次に発注できる入庫の前の日まで" />
        </Kpis>
      </div>
      <div className="mt-5">
        <TrendLegend historyDays={28} />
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
        />
      </div>
      <Definition>
        発注点（日ごと）= その日の翌日から次に発注できる入庫の前の日までに、多めに売れたときの数（予測の合計に、日ごとの余裕の二乗和の平方根を足す）。入庫が近づくほど見る日が減るので、線は下がります。今日の値が、一覧の発注点です。点線（予測で引いた在庫。発注済みは届く日に足す）が線より下にある日は、発注点を下回っています。切れる日 = 届く日に発注済みを足しながら、今の在庫から予測を 1 日ずつ引いて、足りなくなる日。欠品中 = 今の在庫が 0。切れるおそれ = 在庫が 1 以上の組で、次に発注できる入庫の前の日までに、在庫が 0 になる確率（予測と、多めに売れたときの数から）。高は 50% 以上、中は 20% 以上、低は 5% 以上。日付は、5% 以上になる最初の日。
      </Definition>
    </>
  );
}
