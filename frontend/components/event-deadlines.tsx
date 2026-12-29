"use client";

import Link from "next/link";
import { useContext } from "react";
import type { EventDeadlineResult, EventDeadlineRow } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { Definition } from "./report-parts";
import { CARD, DataTable, NOTE_BOX, StoreScope } from "./result-card";
import { StaleStock } from "./stale-stock";
import { StoreDataStatus, storeUrl, useStoreData } from "./store-data";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

/** 行事のタブ（レポートの「在庫」の「行事」） */
const EVENT_TAB = "/reports#stock-event";
const UNREADABLE = "行事の発注の期限を読めませんでした。少し待って、もう一度開いてください。";

/** 行事 × 商品の 1 組と、足りない見込みの店舗。並びは API の順（期限の早い順） */
type EventGroup = { key: string; first: EventDeadlineRow; rows: EventDeadlineRow[] };

function groupsOf(rows: EventDeadlineRow[]): EventGroup[] {
  const groups = new Map<string, EventGroup>();
  for (const row of rows) {
    const key = `${row.event_date}-${row.product_id}`;
    const group = groups.get(key);
    if (group) group.rows.push(row);
    else groups.set(key, { key, first: row, rows: [row] });
  }
  return [...groups.values()];
}

/** 要る数。API と同じ小数 1 桁 */
const formatNeeded = (value: number) => value.toLocaleString("ja-JP", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

/** 期限の幅。店舗で入庫の曜日が違うので、「12/14〜12/15」の形。全店舗で同じなら 1 日だけ */
function deadlineRange({ first, rows }: EventGroup): string {
  const last = rows[rows.length - 1] ?? first;
  return first.order_by === last.order_by ? dayLabel(first.order_by) : `${dayLabel(first.order_by)}〜${dayLabel(last.order_by)}`;
}

/** 期限まで。過ぎていれば、赤で「期限を過ぎた」（データの最後の日が期限の日なら、もう過ぎている） */
function DaysLeft({ row }: { row: EventDeadlineRow }) {
  if (row.overdue) return <span className="font-semibold text-destructive">期限を過ぎた</span>;
  return <>あと {row.days_left} 日</>;
}

/** まとめた行の、いちばん早い期限まで。一部の店舗だけ過ぎているときは、その数を出す */
function GroupDaysLeft({ group }: { group: EventGroup }) {
  const overdue = group.rows.filter((row) => row.overdue).length;
  if (overdue > 0 && overdue < group.rows.length) return <span className="font-semibold text-destructive">{overdue} 店舗が期限を過ぎた</span>;
  return <DaysLeft row={group.first} />;
}

/**
 * 「要対応」の中の、行事の発注の期限（docs/adr/0079-event-order-deadline.md）。行事 × 商品で 1 行にまとめ、店舗は数だけ出す。
 * 各行はレポートの「在庫」の「行事」へ移る。足りない見込みの組が無いときは、置く側（home-briefing.tsx の HomePanels）が出さない。
 */
export function EventAlerts({ rows }: { rows: EventDeadlineRow[] }) {
  return (
    <>
      <h3 id="event-alerts-title" className="border-b border-border pt-5 pb-2 text-[12px] font-medium text-muted-foreground">
        行事の発注の期限
      </h3>
      <ul aria-labelledby="event-alerts-title">
        {groupsOf(rows).map((group) => (
          <li key={group.key}>
            <Link href={EVENT_TAB} className="flex justify-between gap-3 border-b border-border py-3 transition-colors hover:bg-muted">
              <span className="min-w-0">
                <span className="block truncate text-foreground">{group.first.product_name}</span>
                <span className="block text-[12px] text-muted-foreground">
                  {group.first.event_name} {dayLabel(group.first.event_date)}・{group.rows.length === 1 ? group.first.store_name : `${group.rows.length} 店舗`}
                </span>
              </span>
              <span className="text-right text-[12px] whitespace-nowrap tabular-nums">
                <span className="block text-foreground">期限 {deadlineRange(group)}</span>
                <span className="block text-muted-foreground">
                  <GroupDaysLeft group={group} />
                </span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </>
  );
}

/**
 * 在庫のレポートの「行事」（docs/adr/0079-event-order-deadline.md）。行事 × 商品ごとに見出しの行を置き、足りない見込みの店舗を期限の早い順に出す。
 * 月とは関係なく、いつも最新の予測を作った日（ふだんは、データの最後の日）の時点。店舗を選んでいれば、その店舗だけ（選ばなければ、見られる全部）。
 */
export function EventPanel({ storeId }: { storeId?: number }) {
  const state = useStoreData<EventDeadlineResult>(storeUrl("/api/inventory/event-deadlines", storeId), UNREADABLE);
  if (state.kind !== "ready") return <StoreDataStatus state={state} />;

  const { as_of, rows } = state.result;
  if (rows.length === 0)
    return (
      <>
        <StaleStock days={state.result} />
        <p className="text-[13px] text-body">28 日先までの行事で、足りない見込みの商品は、ありません。</p>
      </>
    );

  return (
    <>
      <StaleStock days={state.result} />
      <p className="mb-2.5 text-[12px] text-muted-foreground">
        {as_of} の在庫と、28 日先までの予測から。行事に足りない見込みの店舗を、発注の期限の早い順に
      </p>
      <Table aria-label="行事の発注の期限">
        <TableHeader>
          <TableRow>
            <TableHead className={HEAD}>店舗</TableHead>
            <TableHead className={HEAD}>発注の期限</TableHead>
            <TableHead className={HEAD}>間に合う入庫</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>要る数（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>今の在庫（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>発注済み（個）</TableHead>
            <TableHead className={`${HEAD} ${NUM}`}>足りない見込み（個）</TableHead>
          </TableRow>
        </TableHeader>
        {groupsOf(rows).map((group) => (
          <TableBody key={group.key}>
            <TableRow>
              <th scope="rowgroup" colSpan={7} className="border-b border-border-soft px-3.5 pt-6 pb-2 text-left font-normal">
                <span className="text-[14px] font-semibold text-strong">{group.first.product_name}</span>
                <span className="ml-3 text-[12px] text-muted-foreground">
                  {group.first.event_name} {dayLabel(group.first.event_date)}
                  {group.rows.length > 1 && `・${group.rows.length} 店舗`}
                </span>
              </th>
            </TableRow>
            {group.rows.map((row) => (
              <TableRow key={row.store_id}>
                <TableCell>{row.store_name}</TableCell>
                <TableCell className="whitespace-nowrap tabular-nums">
                  <span className="font-semibold text-strong">{dayLabel(row.order_by)}</span>
                  <span className="ml-2 text-[12px] text-muted-foreground">
                    <DaysLeft row={row} />
                  </span>
                </TableCell>
                <TableCell className="tabular-nums">{dayLabel(row.delivery)}</TableCell>
                <TableCell className={NUM}>{formatNeeded(row.needed)}</TableCell>
                <TableCell className={NUM}>{formatAmount(row.stock)}</TableCell>
                <TableCell className={NUM}>{formatAmount(row.on_order)}</TableCell>
                <TableCell className={`${NUM} font-semibold text-strong`}>{formatAmount(row.shortfall)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        ))}
      </Table>
      <Definition>
        間に合う入庫 = 行事の日までに届く、最後の入庫の日。発注の期限 = その日から、入荷までの日数をさかのぼった日。要る数 = その入庫から次の入庫の前の日までに、多めに売れたときの数。足りない見込み = 要る数から、その入庫までに残る在庫の見込みと発注済みを引いた数（切り上げ）で、発注の数ではありません。
      </Definition>
    </>
  );
}

/** チャットの答えの、行事の発注の期限。日付と数を店舗ごとに読むものなので、グラフは付けず、表だけを出す。 */
export function EventDeadlineResultView({ result }: { result: EventDeadlineResult }) {
  const store = useContext(StoreScope);
  const events = new Set(result.rows.map((row) => `${row.event_name} ${row.event_date}`));
  return (
    <div className={`${CARD} pt-4`}>
      <DataTable
        columns={[{ title: "商品" }, { title: "店舗" }, { title: "発注の期限" }, { title: "残り" }, { title: "足りない見込み（個）", number: true }]}
        rows={result.rows.map((row) => [
          row.product_name,
          row.store_name,
          row.order_by,
          row.overdue ? "期限を過ぎた" : `あと ${row.days_left} 日`,
          formatAmount(row.shortfall),
        ])}
      />
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        {store && <span>店舗: {store}だけ</span>}
        <span>行事: {[...events].join("、")}</span>
        <span>在庫: {result.as_of} まで</span>
        <span>足りない見込みは、発注の数ではありません</span>
      </div>
    </div>
  );
}
