"use client";

import { createContext, useContext, useState, type ReactNode } from "react";
import { sortRows, toCsv, type Column } from "@/lib/table";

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

/** 結果の枠。グラフと表を切り替えられ、根拠は常に出す。 */
export function ResultCard({ chart, table, basis, empty, note }: Props) {
  const tableFirst = useContext(TableFirst);
  const [view, setView] = useState<"chart" | "table">(tableFirst ? "table" : "chart");
  const store = useContext(StoreScope);
  // 予測の根拠にもともとある「店舗:」は、置き換える
  const shownBasis = store ? [`店舗: ${store}だけ`, ...basis.filter((item) => !item.startsWith("店舗:"))] : basis;
  return (
    <div className="card">
      <div className="toggle">
        <button type="button" aria-pressed={view === "chart"} onClick={() => setView("chart")}>
          グラフ
        </button>
        <button type="button" aria-pressed={view === "table"} onClick={() => setView("table")}>
          表
        </button>
      </div>
      {empty ? <p>この期間のデータはありません。</p> : view === "chart" ? chart : table}
      {!empty && note}
      <div className="basis" role="group" aria-label="根拠">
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
    <div className="data-table">
      <table>
        <thead>
          <tr>
            {columns.map((column, i) => {
              const sorted = sort?.index === i ? (sort.descending ? "descending" : "ascending") : undefined;
              return (
                <th key={column.title} scope="col" aria-sort={sorted} className={column.number ? "number" : undefined}>
                  <button type="button" className="sort" onClick={() => setSort({ index: i, descending: sorted === "ascending" })}>
                    {column.title}
                    <span aria-hidden="true">{sorted === "ascending" ? "▲" : sorted === "descending" ? "▼" : "↕"}</span>
                  </button>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {shown.map((cells, row) => (
            <tr key={row}>
              {cells.map((cell, i) => (
                <td key={columns[i]?.title} className={columns[i]?.number ? "number" : undefined}>
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <button type="button" className="secondary save-csv" onClick={save}>
        CSV で保存
      </button>
    </div>
  );
}

export type Bar = { label: string; value: number; text: string };

/** 横向きの棒グラフ。長い名前が並ぶときに使う。値は棒の右に書く。 */
export function BarList({ name, title, bars, max }: { name: string; title?: string; bars: Bar[]; max?: number }) {
  const top = max ?? Math.max(...bars.map((bar) => bar.value), 0);
  return (
    <div className="bar-list" role="img" aria-label={name}>
      {title && <div className="panel-title">{title}</div>}
      {bars.map((bar) => (
        <div key={bar.label} className="bar-row" data-bar={`${bar.label} ${bar.text}`} title={`${bar.label} ${bar.text}`}>
          <span className="bar-row-label">{bar.label}</span>
          <span className="bar-track">
            <span className="bar-fill" style={{ width: `${top > 0 ? (bar.value / top) * 100 : 0}%` }} />
          </span>
          <span className="bar-row-value">{bar.text}</span>
        </div>
      ))}
    </div>
  );
}
