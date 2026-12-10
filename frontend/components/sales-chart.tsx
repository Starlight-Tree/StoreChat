import type { SalesResult, SalesRow } from "@/lib/api";
import { axisFor, cellText, formatAmount, monthLabel } from "@/lib/format";

type Panel = { title: string; rows: SalesRow[] };

// 月と店舗の両方で集計したときは、月ごとの段に店舗を並べる。店舗は 10 あるので、色ではなく名前で区別する
function panelsOf(result: SalesResult): Panel[] {
  if (!(result.group_by.includes("month") && result.group_by.includes("store"))) {
    return [{ title: "", rows: result.rows }];
  }
  const months = [...new Set(result.rows.map((row) => row.month ?? ""))].sort();
  return months.map((month) => ({
    title: monthLabel(month),
    rows: result.rows.filter((row) => row.month === month),
  }));
}

export function SalesChart({ result }: { result: SalesResult }) {
  const axis = axisFor(Math.max(...result.rows.map((row) => row.sales_amount)));
  const names = result.group_by.map((dimension) => (dimension === "month" ? "月別" : "店舗別")).join("・");
  const barLabel = result.group_by.includes("store") ? "store" : "month";

  return (
    <div className="chart" role="img" aria-label={`${names}の売上の棒グラフ`}>
      <div className="unit">売上（{axis.unitName}）</div>
      {panelsOf(result).map((panel) => (
        <div key={panel.title}>
          {panel.title && <div className="panel-title">{panel.title}</div>}
          <div className="plot">
            {axis.ticks.map((tick) => (
              <div key={tick} className="gridline" style={{ bottom: `${(tick / axis.max) * 100}%` }}>
                <span>{formatAmount(tick / axis.unit)}</span>
              </div>
            ))}
            <div className="bars">
              {panel.rows.map((row) => {
                const full = `${result.group_by.map((dimension) => cellText(row, dimension)).join(" ")} ${formatAmount(row.sales_amount)}円`;
                return (
                  // 棒より広い範囲で、値の吹き出しが出る
                  <div key={full} className="slot" data-bar={full} title={full}>
                    <div className="bar" style={{ height: `${(row.sales_amount / axis.max) * 100}%` }} />
                  </div>
                );
              })}
            </div>
          </div>
          <div className="bar-names">
            {panel.rows.map((row) => (
              <span key={`${row.month}-${row.store_id}`}>{cellText(row, barLabel)}</span>
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
