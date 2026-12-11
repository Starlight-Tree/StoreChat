"use client";

import { useState, type ReactNode } from "react";

type Props = {
  chart: ReactNode;
  table: ReactNode;
  basis: string[];
  empty?: boolean;
  /** グラフでも表でも出す補足 */
  note?: ReactNode;
};

/** 結果の枠。グラフと表を切り替えられ、根拠は常に出す。 */
export function ResultCard({ chart, table, basis, empty, note }: Props) {
  const [view, setView] = useState<"chart" | "table">("chart");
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
        {basis.map((item) => (
          <span key={item}>{item}</span>
        ))}
      </div>
    </div>
  );
}

export type Column = { title: string; number?: boolean };

export function DataTable({ columns, rows }: { columns: Column[]; rows: string[][] }) {
  return (
    <table>
      <thead>
        <tr>
          {columns.map((column) => (
            <th key={column.title} scope="col" className={column.number ? "number" : undefined}>
              {column.title}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((cells, row) => (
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
