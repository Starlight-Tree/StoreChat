"use client";

import { useState } from "react";
import type { SalesResult } from "@/lib/api";
import { cellText, dimensionName, formatAmount } from "@/lib/format";
import { SalesChart } from "./sales-chart";

type View = "chart" | "table";

export function SalesResultView({ result }: { result: SalesResult }) {
  const [view, setView] = useState<View>("chart");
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
      {result.rows.length === 0 ? (
        <p>この期間のデータはありません。</p>
      ) : view === "chart" ? (
        <SalesChart result={result} />
      ) : (
        <SalesTable result={result} />
      )}
      {/* 根拠は、グラフでも表でも常に出す */}
      <div className="basis" role="group" aria-label="根拠">
        <strong>根拠</strong>
        <span>
          期間: {result.period.from} 〜 {result.period.to}
        </span>
        <span>指標: 売上</span>
        <span>切り口: {result.group_by.map((dimension) => dimensionName[dimension]).join("・")}</span>
      </div>
    </div>
  );
}

function SalesTable({ result }: { result: SalesResult }) {
  return (
    <table>
      <thead>
        <tr>
          {result.group_by.map((dimension) => (
            <th key={dimension} scope="col">
              {dimensionName[dimension]}
            </th>
          ))}
          <th scope="col" className="number">
            売上（円）
          </th>
        </tr>
      </thead>
      <tbody>
        {result.rows.map((row) => (
          <tr key={`${row.month}-${row.store_id}`}>
            {result.group_by.map((dimension) => (
              <td key={dimension}>{cellText(row, dimension)}</td>
            ))}
            <td className="number">{formatAmount(row.sales_amount)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
