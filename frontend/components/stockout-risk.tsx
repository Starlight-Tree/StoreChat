"use client";

import Link from "next/link";
import { useContext, useId, type ReactNode } from "react";
import type { StockoutReason, StockoutRiskItem, StockoutRiskReason, StockoutRiskResult, StockoutRiskTopReason } from "@/lib/api";
import { dayLabel, formatAmount, formatRounded } from "@/lib/format";
import { stateOf } from "./reorder";
import { CARD, NOTE_BOX, StoreScope } from "./result-card";
import { itemHref } from "./stock-trend";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

/** セルの 2 段目 */
const Sub = ({ children }: { children: ReactNode }) => <span className="block text-[13px] text-muted-foreground"> {children}</span>;

/** 件数の棒。いちばん多いものを、幅いっぱいにする。数は文字で出すので、読み上げには渡さない */
const CountBar = ({ count, most }: { count: number; most: number }) => (
  <span aria-hidden className="block h-2.5 rounded-r-[4px] bg-chart-1" style={{ width: `${(count / Math.max(most, 1)) * 100}%` }} />
);

const arrival = (item: StockoutRiskItem) => (item.arrives_on ? `${dayLabel(item.arrives_on)} に ${formatAmount(item.on_order)} 個届く` : undefined);

const sameItem = (a: StockoutRiskItem, b: StockoutRiskItem) => a.store_id === b.store_id && a.product_id === b.product_id;

/** 商品の名前。在庫の推移を開ける */
const ItemLink = ({ item }: { item: StockoutRiskItem }) => (
  <Link href={itemHref(item.store_id, item.product_id)} className="text-primary underline-offset-2 hover:underline">
    {item.product_name}
  </Link>
);

/** どの商品か */
function Products({ items, total }: { items: StockoutRiskItem[]; total: number }) {
  return (
    <div>
      <p className="mb-2 text-[13px] text-muted-foreground">
        {total} 件のうち、機会ロスの大きい順に {items.length} 件
      </p>
      <Table aria-label="欠品リスクが高い商品">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>商品</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>売れる見込み</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>欠品リスク</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>機会ロス</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((item) => {
            // 言葉と切り捨ての決まりは、発注点の一覧の「状態」と同じ
            const state = stateOf({ ...item, risk_tier: "high", next_orderable_delivery: item.until });
            const coming = arrival(item);
            return (
              <TableRow key={`${item.store_id}-${item.product_id}`}>
                <TableCell className="align-top">
                  <ItemLink item={item} />
                  <Sub>{item.store_name}</Sub>
                </TableCell>
                <TableCell className={`${NUM} align-top`}>
                  {formatAmount(item.stock)} 個{coming && <Sub>{coming}</Sub>}
                </TableCell>
                <TableCell className={`${NUM} align-top`}>
                  {formatRounded(item.expected_units)} 個<Sub>{dayLabel(item.until)} まで</Sub>
                </TableCell>
                <TableCell className={`${NUM} align-top`}>
                  <span className="font-semibold" style={{ color: state?.color }}>
                    {state?.label}
                  </span>
                  <Sub>{item.runs_out_on ? `${dayLabel(item.runs_out_on)} に切れる見込み` : state?.detail}</Sub>
                </TableCell>
                <TableCell className={`${NUM} align-top`}>{formatAmount(item.lost_sales)} 円</TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}

/**
 * 今の在庫が、いつ切れるか（docs/adr/0084-verified-questions.md）。runs_out_on は、予測どおりに売れたときに切れる日。
 * 切れる日より前に届く予定があれば、届いても足りないことを書く。切れる日が無ければ、多めに売れたときだけ切れる
 */
function runsOut({ stock, on_order, arrives_on, runs_out_on }: StockoutRiskItem): string {
  const left = `残り ${formatAmount(stock)} 個`;
  if (!runs_out_on) return `${left}。予測どおりなら足りるが、多めに売れると切れる`;
  const end = `${dayLabel(runs_out_on)} に切れる見込み`;
  if (!arrives_on) return `${left}で、${end}`;
  if (arrives_on <= runs_out_on) return `${left}。${dayLabel(arrives_on)} に ${formatAmount(on_order)} 個届いても、${end}`;
  return `${left}で、${end}（次の入庫は ${dayLabel(arrives_on)} に ${formatAmount(on_order)} 個）`;
}

const REASON: Record<StockoutReason, { name: string; rule: string; text: (item: StockoutRiskItem) => string }> = {
  missed_delivery: {
    name: "入庫が届かなかった",
    rule: "直近 7 日に、届くはずの入庫が無かった",
    text: (item) => `${item.missed_on ? `${dayLabel(item.missed_on)} までに` : ""}届くはずの ${formatAmount(item.missed_units)} 個が届かず、${runsOut(item)}`,
  },
  selling_fast: {
    name: "いつもより速く売れた",
    rule: "直近 7 日の販売数が、その前の 4 週間の 1.2 倍以上",
    text: (item) => `1 日 ${item.usual_units.toFixed(1)} 個 → ${item.week_units.toFixed(1)} 個。${runsOut(item)}`,
  },
  little_margin: { name: "在庫に余裕がない", rule: "入庫も売れ方も、いつもどおり", text: runsOut },
};

/** 答えの中の 1 区画。見出しを名前にする */
function Part({ title, children }: { title: string; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id}>
      <h3 id={id} className="mb-3 text-[13px] font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
    </section>
  );
}

/** 機会ロスの大きい商品の、1 件ずつの理由。最初の画面の 3 件と同じ組 */
function TopReasons({ top }: { top: StockoutRiskTopReason[] }) {
  return (
    <Part title={`機会ロスの大きい ${top.length} 件`}>
      <ul className="flex flex-col">
        {top.map(({ reason, item }) => (
          <li key={`${item.store_id}-${item.product_id}`} className="flex flex-col gap-1 border-t border-border py-3 first:border-t-0 first:pt-0 last:pb-0">
            <span className="flex flex-wrap items-baseline justify-between gap-x-4 text-[15px] text-foreground tabular-nums">
              <span className="font-semibold">
                <ItemLink item={item} />
                <span className="ml-2 text-[13px] font-normal text-muted-foreground"> {item.store_name} </span>
              </span>
              <span className="text-[14px] whitespace-nowrap">機会ロス {formatAmount(item.lost_sales)} 円 </span>
            </span>
            <span className="text-[14px] text-body tabular-nums">
              <b className="mr-2 font-semibold">{REASON[reason].name}</b> {REASON[reason].text(item)}
            </span>
          </li>
        ))}
      </ul>
    </Part>
  );
}

/** なぜか。理由ごとの件数と、例を 1 つずつ。上の 3 件（top）と同じ組は、例に出さない */
function Reasons({ reasons, total, top }: { reasons: StockoutRiskReason[]; total: number; top: StockoutRiskTopReason[] }) {
  const most = Math.max(...reasons.map(({ count }) => count));
  return (
    <Part title={`${formatAmount(total)} 件の、理由ごとの件数`}>
      <ul className="flex flex-col gap-5">
        {reasons.map(({ reason, count, example }) => (
          <li key={reason} className="flex flex-col gap-1.5">
            <span className="flex justify-between gap-4 text-[15px] font-semibold text-foreground tabular-nums">
              <span>{REASON[reason].name} </span>
              <span>{count} 件 </span>
            </span>
            <CountBar count={count} most={most} />
            <span className="text-[13px] text-muted-foreground">{REASON[reason].rule} </span>
            {!top.some(({ item }) => sameItem(item, example)) && (
              <span className="text-[13px] text-body tabular-nums">
                例: {example.store_name}の{example.product_name}。{REASON[reason].text(example)}
              </span>
            )}
          </li>
        ))}
      </ul>
    </Part>
  );
}

/** どの店舗に多いか */
function Stores({ stores }: { stores: NonNullable<StockoutRiskResult["stores"]> }) {
  const most = Math.max(...stores.map(({ count }) => count));
  return (
    <Table aria-label="店舗ごとの、欠品リスクが高い商品">
      <TableHeader>
        <TableRow>
          <TableHead className={HEAD}>店舗</TableHead>
          <TableHead className={`${HEAD} ${NUM}`}>件数</TableHead>
          <TableHead className="w-1/2" aria-hidden />
          <TableHead className={`${HEAD} ${NUM}`}>機会ロス</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {stores.map((store) => (
          <TableRow key={store.store_id}>
            <TableCell className="whitespace-nowrap">{store.store_name}</TableCell>
            <TableCell className={NUM}>{store.count} 件</TableCell>
            <TableCell aria-hidden>
              <CountBar count={store.count} most={most} />
            </TableCell>
            <TableCell className={NUM}>{formatAmount(store.lost_sales)} 円</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

/** カテゴリは、多い順に 2 つまで出す */
const TOP_CATEGORIES = 2;

/** いつまでに発注すればよいか */
function Deadlines({ deadlines }: { deadlines: NonNullable<StockoutRiskResult["deadlines"]> }) {
  return (
    <Table aria-label="発注の期限ごとの、欠品リスクが高い商品">
      <TableHeader>
        <TableRow>
          <TableHead className={HEAD}>発注の期限</TableHead>
          <TableHead className={HEAD}>届く日</TableHead>
          <TableHead className={`${HEAD} ${NUM}`}>件数</TableHead>
          <TableHead className={`${HEAD} ${NUM}`}>機会ロス</TableHead>
          <TableHead className={HEAD}>多いカテゴリ</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {deadlines.map((deadline) => (
          <TableRow key={deadline.order_by}>
            <TableCell className="font-semibold text-strong tabular-nums">{dayLabel(deadline.order_by)}</TableCell>
            <TableCell className="whitespace-nowrap tabular-nums">{deadline.deliveries.map(dayLabel).join("・")}</TableCell>
            <TableCell className={NUM}>{deadline.count} 件</TableCell>
            <TableCell className={NUM}>{formatAmount(deadline.lost_sales)} 円</TableCell>
            <TableCell>
              {deadline.categories
                .slice(0, TOP_CATEGORIES)
                .map(({ name, count }) => `${name} ${count} 件`)
                .join("・")}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

const HIGH = "「高」は、次に発注できる入庫の前の日までに、在庫が 0 になる確率が 50% 以上のもの。件数は、店舗と商品の組で数えます";
const BASIS: Record<StockoutRiskResult["view"], string> = {
  products: `${HIGH}。発注の数は決めません`,
  reasons: "在庫・発注・販売の記録を数えて分けたもので、原因の証明ではありません。1 件は、上から順に当てはめて 1 つだけに数えます",
  stores: HIGH,
  deadlines: "発注の期限は、次に発注できる入庫の日から、入荷までの日数をさかのぼった日。期限までに発注しても、届く前に切れることがあります。発注の数は決めません",
};

/** 欠品リスクが高い商品の内訳（docs/adr/0081-ask-about-stockout-risk.md）。結論の文は、答えの文に出る。ここには、聞かれた切り口 1 つだけを出す。 */
export function StockoutRiskResultView({ result }: { result: StockoutRiskResult }) {
  const store = useContext(StoreScope) ?? result.store_name;
  const top = result.top_reasons ?? [];
  return (
    <div className={`${CARD} gap-6 pt-5`}>
      {result.items && <Products items={result.items} total={result.total} />}
      {top.length > 0 && <TopReasons top={top} />}
      {result.reasons && <Reasons reasons={result.reasons} total={result.total} top={top} />}
      {result.stores && <Stores stores={result.stores} />}
      {result.deadlines && <Deadlines deadlines={result.deadlines} />}
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        {store && <span>店舗: {store}だけ</span>}
        <span>在庫の日: {result.as_of}</span>
        <span>{BASIS[result.view]}</span>
      </div>
    </div>
  );
}
