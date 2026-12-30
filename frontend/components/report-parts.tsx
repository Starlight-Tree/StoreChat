"use client";

import { useState, type KeyboardEvent, type ReactNode } from "react";
import type { MonthlyReport } from "@/lib/api";
import { formatGrowth, growthInWords } from "@/lib/format";

export type Figures = MonthlyReport["total"];

// 選ぶ欄（月・店舗）
export const SELECT = "h-7 cursor-pointer rounded-md border border-transparent bg-transparent px-2 text-[13px] text-foreground hover:bg-muted";

// 凡例の印（四角）
export const KEY = "before:mr-1.5 before:inline-block before:size-3 before:rounded-[3px] before:align-[-1px] before:content-['']";
// 凡例の印（線）。実線か点線かは、使う側で足す
export const LINE_KEY = "before:mr-1.5 before:inline-block before:w-5 before:border-t-2 before:align-middle before:content-['']";

// 指標の並び。枠で囲まず、左から並べる。欄が狭いときは 2 列（1 行に並べると、大きい数の単位が次の行に落ちる）。幅は、画面でなくこの欄で見る
export const KPI_ROW = "grid grid-cols-2 gap-x-10 gap-y-3 border-b border-border @min-[40rem]:flex";
// 指標 1 つ。下の線は、売上のページで選んだ指標の印に使う（ほかは透明で、高さだけそろえる）
export const KPI_ITEM = "-mb-px border-b-2 border-transparent pb-2.5";

/** 指標の帯（商品・在庫・会員の来店）。押せない、読むだけの数 */
export function Kpis({ children }: { children: ReactNode }) {
  return (
    <div className="@container">
      <div className={KPI_ROW}>{children}</div>
    </div>
  );
}

export type KpiText = { label: ReactNode; value: string; unit?: string; note?: ReactNode };

/** 指標 1 つの中身（名前・数・補足）。ボタンの中にも置くので、span で組む */
export function KpiBody({ label, value, unit, note }: KpiText) {
  return (
    <>
      <span className="block text-[12px] text-muted-foreground">{label}</span>
      <span data-value className="block text-[1.5rem] leading-[1.3] font-bold whitespace-nowrap text-strong tabular-nums">
        {value}
        {unit && (
          <>
            {" "}
            <small className="text-[0.8rem] font-medium text-muted-foreground">{unit}</small>
          </>
        )}
      </span>
      <span className="block min-h-[1.2em] text-[12px] text-muted-foreground">{note}</span>
    </>
  );
}

export function Kpi({ id, ...text }: { id: string } & KpiText) {
  return (
    <div data-kpi={id} className={KPI_ITEM}>
      <KpiBody {...text} />
    </div>
  );
}

/** 前年比などの増減。増えたら緑、減ったら赤。丸めて 0 と、値がないときは、色を付けない */
export function Growth({ ratio, words = false }: { ratio?: number; words?: boolean }) {
  const text = formatGrowth(ratio);
  return <span className={text.startsWith("+") ? "text-up" : text.startsWith("-") ? "text-down" : undefined}>{words ? growthInWords(ratio) : text}</span>;
}

export const Definition = ({ children }: { children: ReactNode }) => <p className="mt-3 text-[12px] text-muted-foreground">{children}</p>;

type Tab = { id: string; name: string; caption?: string; content: ReactNode };

/** ページの中のタブ。矢印キーで移れる（選んでいるタブだけが Tab キーの対象） */
export function Tabs({ label, tabs, initial, onSelect }: { label: string; tabs: Tab[]; initial?: string; onSelect?: (id: string) => void }) {
  const [selected, setSelected] = useState(initial ?? tabs[0]?.id);
  const current = tabs.find((item) => item.id === selected) ?? tabs[0];
  function select(id: string) {
    setSelected(id);
    onSelect?.(id);
  }
  function move(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = tabs[(index + step + tabs.length) % tabs.length];
    if (!next) return;
    select(next.id);
    document.getElementById(`tab-${next.id}`)?.focus();
  }
  return (
    <>
      <div role="tablist" aria-label={label} className="mt-4 flex gap-1 border-b border-border">
        {tabs.map(({ id, name }, index) => (
          <button
            key={id}
            id={`tab-${id}`}
            type="button"
            role="tab"
            aria-selected={current?.id === id}
            aria-controls="report-panel"
            tabIndex={current?.id === id ? 0 : -1}
            className="-mb-px cursor-pointer border-0 border-b-2 border-transparent bg-transparent px-3.5 py-2 text-[13.5px] text-muted-foreground aria-selected:border-primary aria-selected:font-bold aria-selected:text-strong"
            onClick={() => select(id)}
            onKeyDown={(event) => move(event, index)}
          >
            {name}
          </button>
        ))}
      </div>
      {current && (
        <div id="report-panel" role="tabpanel" aria-labelledby={`tab-${current.id}`} className="pt-4">
          {current.caption && <p className="mb-2.5 text-[12px] text-muted-foreground">{current.caption}</p>}
          {current.content}
        </div>
      )}
    </>
  );
}


/** 表の 1 行（地域か店舗）。数は、API が割り算まで済ませたもの */
export type Row = { id: number; name: string; figures: Figures; share?: number };

/** 内訳のタブ（地域別・店舗別）。地域の小計は、本部が全店舗を見るときだけ届く */
export function breakdown(regions: MonthlyReport["regions"], stores: MonthlyReport["stores"], table: (head: string, rows: Row[]) => ReactNode): Tab[] {
  const byStore = { id: "stores", name: "店舗別", content: table("店舗", stores.map((store) => ({ id: store.store_id, name: store.store_name, figures: store.figures, share: store.sales_share }))) };
  if (regions.length === 0) return [byStore];
  const byRegion = { id: "regions", name: "地域別", content: table("地域", regions.map((region) => ({ id: region.region_id, name: region.region_name, figures: region.figures, share: region.sales_share }))) };
  return [byRegion, byStore];
}
