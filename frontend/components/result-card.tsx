"use client";

import { createContext, useContext, useState, type ReactNode } from "react";
import { sortRows, toCsv, type Column } from "@/lib/table";
import { Button } from "./ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

type Props = {
  chart: ReactNode;
  table: ReactNode;
  basis: string[];
  empty?: boolean;
  /** グラフでも表でも出す補足 */
  note?: ReactNode;
};

/** 店長のとき、結果を絞った店舗の名前。 */
export const StoreScope = createContext<string | undefined>(undefined);

/** 質問が表を頼んでいるとき、最初から表を出す。 */
export const TableFirst = createContext(false);

/** 結果の枠 */
export const CARD = "flex flex-col gap-4 rounded-lg border border-border bg-card px-6 pt-2 pb-6";
/** 根拠や当たり具合を、まとめて出す帯 */
export const NOTE_BOX = "flex flex-wrap gap-x-6 gap-y-1 rounded-md bg-background px-4 py-3 text-[13px] text-body";
/** グラフ（凡例・単位・棒を、縦に並べる） */
export const CHART = "flex flex-col gap-5";
/** グラフと表の切り替え（下線のタブの形） */
const TAB =
  "-mb-px min-h-11 rounded-t-[6px] border-b-2 border-transparent px-3.5 text-[14px] text-muted-foreground hover:bg-tag hover:text-foreground aria-pressed:border-b-primary aria-pressed:font-bold aria-pressed:text-foreground";
const NUMBER = "text-right tabular-nums";

/** 結果の枠。グラフと表を切り替えられ、根拠は常に出す。 */
export function ResultCard({ chart, table, basis, empty, note }: Props) {
  const tableFirst = useContext(TableFirst);
  const [view, setView] = useState<"chart" | "table">(tableFirst ? "table" : "chart");
  const store = useContext(StoreScope);
  // 予測の根拠にもともとある「店舗:」は、置き換える
  const shownBasis = store ? [`店舗: ${store}だけ`, ...basis.filter((item) => !item.startsWith("店舗:"))] : basis;
  return (
    <div className={CARD}>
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
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        {shownBasis.map((item) => (
          <span key={item}>{item}</span>
        ))}
      </div>
    </div>
  );
}

/** 結果の表。列の見出しを押すと並べ替わり、見えている並びのまま CSV で保存できる。 */
export function DataTable({ columns, rows }: { columns: Column[]; rows: string[][] }) {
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
      <Button type="button" variant="outline" className="self-end" onClick={save}>
        CSV で保存
      </Button>
    </div>
  );
}

export type Bar = { label: string; value: number; text: string };

/** 横向きの棒グラフ。長い名前が並ぶときに使う。値は棒の右に書く。 */
export function BarList({ name, title, bars, max }: { name: string; title?: string; bars: Bar[]; max?: number }) {
  const top = max ?? Math.max(...bars.map((bar) => bar.value), 0);
  return (
    <div className="flex flex-col gap-1.5" role="img" aria-label={name}>
      {title && <div className="mb-1 text-[14px] font-bold">{title}</div>}
      {bars.map((bar) => (
        <div key={bar.label} className="grid grid-cols-[minmax(120px,220px)_1fr_120px] items-center gap-3 text-[13px]" data-bar={`${bar.label} ${bar.text}`} title={`${bar.label} ${bar.text}`}>
          <span>{bar.label}</span>
          <span className="block h-3.5">
            <span className="block h-full rounded-r-[4px] bg-chart-1" style={{ width: `${top > 0 ? (bar.value / top) * 100 : 0}%` }} />
          </span>
          <span className="text-right tabular-nums">{bar.text}</span>
        </div>
      ))}
    </div>
  );
}
