"use client";

import { useContext, useId, type ReactNode } from "react";
import type { ChangeCalendar, ChangeCause, ChangePart, ChangeShift, SalesChangeResult } from "@/lib/api";
import { formatAmount, formatGrowth, formatPercent, formatRounded } from "@/lib/format";
import { ChevronDownIcon } from "./icons";
import { Growth } from "./report-parts";
import { CARD, InPanel, NOTE_BOX, StoreScope } from "./result-card";

/** 差の金額（"-88 万円"、"+2,500 円"）。1 万円以上は、万円に丸める */
function signedYen(yen: number): string {
  const size = Math.abs(yen);
  const text = size < 10_000 ? `${formatAmount(size)} 円` : `${formatRounded(size / 10_000)} 万円`;
  return yen < 0 ? `-${text}` : `+${text}`;
}

const ratioOf = ({ now, before }: { now: number; before: number }) => (before > 0 ? now / before : undefined);

/** 答えの中の 1 区画。見出しを名前にする */
function Part({ title, note, children }: { title: string; note?: ReactNode; children: ReactNode }) {
  const id = useId();
  return (
    <section aria-labelledby={id} className="min-w-0">
      <h3 id={id} className="mb-2 text-[12px] font-medium text-muted-foreground">
        {title}
      </h3>
      {children}
      {note && <p className="mt-2 text-[12px] text-muted-foreground">{note}</p>}
    </section>
  );
}

/** 客数か客単価。増減と、売上の差のうちの金額を大きく、前と今の値を小さく出す */
function Cause({ name, cause, unit }: { name: string; cause: ChangeCause; unit: string }) {
  return (
    <li className="flex flex-col gap-0.5 rounded-lg bg-background px-4 py-3 tabular-nums">
      <span className="text-[13px] text-body">{name} </span>
      <span className="flex flex-wrap items-baseline gap-x-3">
        <b className="text-[20px] leading-[1.4] font-semibold">
          <Growth ratio={ratioOf(cause)} />
        </b>{" "}
        <span className="text-[13px] text-foreground">売上 {signedYen(cause.effect)}分</span>{" "}
      </span>
      <span className="text-[12px] text-muted-foreground">
        {formatRounded(cause.before)} {unit} → {formatRounded(cause.now)} {unit}
      </span>
    </li>
  );
}

/** 差を、まん中の線から左（減った）か右（増えた）へ伸びる棒で並べる。向きと符号でも分かるので、色だけに頼らない */
function Parts({ parts }: { parts: ChangePart[] }) {
  const largest = Math.max(...parts.map(({ now, before }) => Math.abs(now - before)), 1);
  return (
    <ul className="flex flex-col gap-1.5 text-[13px] tabular-nums">
      {parts.map((part) => {
        const diff = part.now - part.before;
        return (
          <li key={part.name} className="grid grid-cols-[6.5rem_minmax(2rem,1fr)_5.5rem_3.5rem] items-center gap-x-3 in-data-panel:grid-cols-[5rem_minmax(2rem,1fr)_5rem_3.25rem] in-data-panel:gap-x-2">
            <span className="truncate text-foreground" title={part.name}>
              {part.name}{" "}
            </span>
            <span aria-hidden className="relative h-2.5 before:absolute before:-inset-y-1 before:left-1/2 before:w-px before:bg-border before:content-['']">
              <span
                className={`absolute inset-y-0 ${diff < 0 ? "right-1/2 rounded-l-[4px] bg-down" : "left-1/2 rounded-r-[4px] bg-up"}`}
                style={{ width: `${(Math.abs(diff) / largest) * 50}%` }}
              />
            </span>
            <span className="text-right whitespace-nowrap text-foreground">{signedYen(diff)} </span>
            <span className="text-right text-[12px] text-muted-foreground">{formatGrowth(ratioOf(part))}</span>
          </li>
        );
      })}
    </ul>
  );
}

const DAY_NAME: Record<ChangeCalendar["days"][number]["kind"], string> = { weekend: "土日", holiday: "平日の祝日", weekday: "平日" };

/** 欠品率と平均気温。どちらも、前 → 今 */
function Shifts({ shifts }: { shifts: string[] }) {
  return (
    <ul className="flex flex-wrap gap-x-6 gap-y-1 text-[13px] text-foreground tabular-nums">
      {shifts.map((shift) => (
        <li key={shift}>{shift}</li>
      ))}
    </ul>
  );
}

/**
 * 売上が動いた理由（docs/adr/0080-why-sales-changed.md）。結論の 1 文は、答えの文に出る。
 * ここには、客数と客単価・店舗・カテゴリ・暦に分けた差と、ほかの数字を出す。API が分けられなかったものは出さない。
 */
export function SalesChangeResultView({ result }: { result: SalesChangeResult }) {
  const scope = useContext(StoreScope) ?? result.store_name;
  const inPanel = useContext(InPanel);
  const { customers, spend, stores, stores_share, categories, calendar, stockout_rate, mean_temp } = result;
  const down = result.sales.now < result.sales.before;

  const others: { shift?: ChangeShift; text: (shift: ChangeShift) => string }[] = [
    { shift: stockout_rate, text: ({ now, before }) => `欠品率 ${formatPercent(before, 2)} → ${formatPercent(now, 2)}` },
    { shift: mean_temp, text: ({ now, before }) => `平均気温 ${before.toFixed(1)}℃ → ${now.toFixed(1)}℃` },
  ];
  const shifts = (moved: boolean) => others.flatMap(({ shift, text }) => (shift && shift.moved === moved ? [text(shift)] : []));

  const calendarPart = calendar && (
    <Part title="暦">
      <p className="flex flex-wrap gap-x-4 text-[13px] text-foreground tabular-nums">
        <span>{calendar.days.map(({ kind, now, before }) => `${DAY_NAME[kind]}が ${before} 日 → ${now} 日`).join("、")}</span>
        <span>売上 {signedYen(calendar.effect)}分</span>
      </p>
    </Part>
  );
  const rest = (
    <>
      {shifts(false).length > 0 && (
        <Part title="ほとんど変わっていないもの">
          <Shifts shifts={shifts(false)} />
        </Part>
      )}
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        {scope && <span>店舗: {scope}だけ</span>}
        <span>
          期間: {result.period.from} 〜 {result.period.to}
        </span>
        <span>
          比べた期間: {result.compare_period.from} 〜 {result.compare_period.to}
        </span>
        <span>差を計算で分けたもので、原因の証明ではありません。近くの店の開店など、データに無い理由は分かりません</span>
      </div>
    </>
  );
  // パネルでは、大きい理由だけを見せ、暦・変わっていないもの・根拠は畳む
  const folded = [calendar && "暦", shifts(false).length > 0 && "変わっていないもの", "根拠"].filter(Boolean).join("・");

  return (
    <div className={`${CARD} @container gap-6 pt-5 in-data-panel:gap-4 in-data-panel:pt-4`}>
      {customers && spend && (
        <Part title="客数と客単価">
          <ul className="grid gap-3 in-data-panel:grid-cols-2 in-data-panel:gap-2.5 @min-[30rem]:grid-cols-2">
            <Cause name="客数" cause={customers} unit="人" />
            <Cause name="客単価" cause={spend} unit="円" />
          </ul>
        </Part>
      )}
      {!!stores?.length && (
        <Part title="店舗" note={stores_share !== undefined && `この ${stores.length} 店舗で、${down ? "減った" : "増えた"}分の ${formatPercent(stores_share, 0)}`}>
          <Parts parts={stores} />
        </Part>
      )}
      {categories.length > 0 && (
        <Part title="カテゴリ">
          <Parts parts={categories} />
        </Part>
      )}
      {!inPanel && calendarPart}
      {shifts(true).length > 0 && (
        <Part title="同じ時期に変わったもの" note="売上への影響は、計算していません">
          <Shifts shifts={shifts(true)} />
        </Part>
      )}
      {inPanel ? (
        <details className="group -mb-4 border-t border-border">
          <summary className="flex min-h-11 cursor-pointer list-none items-center justify-between gap-3 text-[13px] font-medium text-foreground [&::-webkit-details-marker]:hidden">
            {folded}
            <span className="group-open:rotate-180">
              <ChevronDownIcon size={14} />
            </span>
          </summary>
          <div className="flex flex-col gap-4 pt-1 pb-4">
            {calendarPart}
            {rest}
          </div>
        </details>
      ) : (
        rest
      )}
    </div>
  );
}
