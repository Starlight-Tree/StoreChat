"use client";

import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { sortRows, toCsv, type Column } from "@/lib/table";
import { Button } from "./ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

type Props = {
  chart: ReactNode;
  table: ReactNode;
  basis: string[];
  /** 表の行の数。少ない表だけ、グラフと並べる */
  rows: number;
  empty?: boolean;
  /** グラフでも表でも出す補足 */
  note?: ReactNode;
};

/** 結果を 1 店舗に絞ったとき（店長の担当の店舗か、質問で言われた店舗）、その店舗の名前。 */
export const StoreScope = createContext<string | undefined>(undefined);

/** 質問が表を頼んでいるとき、最初から表を出す。 */
export const TableFirst = createContext(false);

/** 会話のページの中か。広いカードでは、グラフと表を並べる（docs/adr/0086-conversation-page.md） */
export const WideResults = createContext(false);
/** ホームの右の、会話のパネルの中か。幅が 440px なので、棒を横にし、長い答えの終わりを畳む */
export const InPanel = createContext(false);
/** グラフと表を並べるのに要る、カードの中身の幅（px）。グラフと表が 440 ずつ＋間 32 */
const SIDE_BY_SIDE = 912;
/** グラフと並べる表の、行の数の上限。これより多いと、半分の幅のグラフで名前が重なり（10 店舗）、カードも縦に伸びすぎる。カテゴリ（6）と地域は入る */
const SIDE_ROWS = 7;

/** 結果の枠 */
export const CARD = "flex flex-col gap-4 rounded-lg border border-border bg-card px-6 pt-2 pb-6 in-data-panel:gap-3 in-data-panel:px-4 in-data-panel:pb-4";
/** 根拠や当たり具合を、まとめて出す帯 */
export const NOTE_BOX = "flex flex-wrap gap-x-6 gap-y-1 rounded-md bg-background px-4 py-3 text-[12px] text-body";
/** グラフ（凡例・単位・棒を、縦に並べる） */
export const CHART = "flex flex-col gap-5";
/** グラフと表の切り替え（下線のタブの形） */
const TAB =
  "-mb-px min-h-11 rounded-t-[6px] border-b-2 border-transparent px-3.5 text-[13px] text-muted-foreground hover:bg-tag hover:text-foreground aria-pressed:border-b-primary aria-pressed:font-bold aria-pressed:text-foreground";
const NUMBER = "text-right tabular-nums";

/** 結果の枠。グラフと表を切り替えられ、根拠は常に出す。 */
export function ResultCard({ chart, table, basis, rows, empty, note }: Props) {
  const tableFirst = useContext(TableFirst);
  const [view, setView] = useState<"chart" | "table">(tableFirst ? "table" : "chart");
  const store = useContext(StoreScope);
  // 予測の根拠にもともとある「店舗:」は、置き換える
  const shownBasis = store ? [`店舗: ${store}だけ`, ...basis.filter((item) => !item.startsWith("店舗:"))] : basis;
  // 会話のページで、カードが広く、表が短いときは、切り替えをやめて、グラフと表を並べる
  const allowWide = useContext(WideResults);
  const card = useRef<HTMLDivElement>(null);
  const [wide, setWide] = useState(false);
  useEffect(() => {
    if (!allowWide || !card.current) return;
    const resized = new ResizeObserver(([entry]) => setWide((entry?.contentRect.width ?? 0) >= SIDE_BY_SIDE));
    resized.observe(card.current);
    return () => resized.disconnect();
  }, [allowWide]);
  const grounds = (
    <div className={NOTE_BOX} role="group" aria-label="根拠">
      <strong>根拠</strong>
      {shownBasis.map((item) => (
        <span key={item}>{item}</span>
      ))}
    </div>
  );
  if (wide && !empty && rows <= SIDE_ROWS)
    return (
      <div ref={card} className={`${CARD} pt-6`}>
        <div className="result-pair grid grid-cols-[repeat(2,minmax(0,1fr))] items-start gap-8">
          {chart}
          {table}
        </div>
        {note}
        {grounds}
      </div>
    );
  return (
    <div ref={card} className={CARD}>
      <div className="flex gap-1 border-b border-border">
        <Button variant="ghost" size="none" type="button" className={TAB} aria-pressed={view === "chart"} onClick={() => setView("chart")}>
          グラフ
        </Button>
        <Button variant="ghost" size="none" type="button" className={TAB} aria-pressed={view === "table"} onClick={() => setView("table")}>
          表
        </Button>
      </div>
      {empty ? <p>この期間のデータはありません。</p> : view === "chart" ? chart : table}
      {!empty && note}
      {grounds}
    </div>
  );
}

/** 結果の表。列の見出しを押すと並べ替わり、見えている並びのまま CSV で保存できる（csv が false なら、保存は出さない）。 */
export function DataTable({ columns, rows, csv = true }: { columns: Column[]; rows: string[][]; csv?: boolean }) {
  const [sort, setSort] = useState<{ index: number; descending: boolean }>();
  const shown = sort ? sortRows(rows, sort.index, columns[sort.index]?.number ?? false, sort.descending) : rows;

  function save() {
    const url = URL.createObjectURL(new Blob([toCsv(columns, shown)], { type: "text/csv;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = "storechat.csv";
    link.click();
    URL.revokeObjectURL(url);
  }

  return (
    <div className="flex flex-col gap-3">
      <Table>
        <TableHeader>
          <TableRow>
            {columns.map((column, i) => {
              const sorted = sort?.index === i ? (sort.descending ? "descending" : "ascending") : undefined;
              return (
                <TableHead key={column.title} scope="col" aria-sort={sorted} className={column.number ? NUMBER : undefined}>
                  <Button variant="ghost" size="none" type="button" className="p-0" onClick={() => setSort({ index: i, descending: sorted === "ascending" })}>
                    {column.title}
                    <span aria-hidden="true" className="ml-1 text-[11px] text-muted-foreground">
                      {sorted === "ascending" ? "▲" : sorted === "descending" ? "▼" : "↕"}
                    </span>
                  </Button>
                </TableHead>
              );
            })}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((cells, row) => (
            <TableRow key={row}>
              {cells.map((cell, i) => (
                <TableCell key={columns[i]?.title} className={columns[i]?.number ? NUMBER : undefined}>
                  {cell}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {csv && (
        <Button type="button" variant="outline" className="self-end" onClick={save}>
          CSV で保存
        </Button>
      )}
    </div>
  );
}

