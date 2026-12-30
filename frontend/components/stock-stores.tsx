import Link from "next/link";
import type { StockTrendResult } from "@/lib/api";
import { formatAmount } from "@/lib/format";
import { stateOf } from "./reorder";
import { itemHref, recentOrders } from "./stock-trend";
import { average, morningPoints } from "./stock-trend-chart";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

/** 小さなグラフの大きさと、上下左右の余白（px） */
const GRAPH = { width: 260, height: 38, pad: 4 };

// 見出しは地の色にする。見ている店舗の行に色を付けるので、1 行目を見ているときに、見出しとくっついて見えないように
const NAME = `${HEAD} bg-transparent font-medium text-muted-foreground`;

/** 在庫が切れた日（終わりの在庫が 0 の日。今日も入る） */
const emptyDays = (trend: StockTrendResult) => trend.history.filter((day) => day.stock === 0);

/** 小さなグラフ 1 つ分の、在庫の線（大きなグラフと同じ点）と、発注点の平均。過去の発注の日が無ければ、発注点は無い */
function graphOf(trend: StockTrendResult) {
  const line = morningPoints(trend.as_of, trend.history, [], trend.stock).flatMap((point) => (point.actual === undefined ? [] : [{ x: point.x, y: point.actual }]));
  const orders = recentOrders(trend);
  return { trend, line, reorderLine: orders.length > 0 ? average(orders.map((order) => order.reorder_line)) : undefined };
}

/**
 * 店舗の直近 28 日の在庫。線は入荷の所で縦に上がり、赤い線は発注点の平均、赤い点は在庫が切れた日（大きなグラフと同じく、1 日の終わりの所）。
 * top は縦の目盛りの上の端で、全店舗で同じ値を渡す
 */
function StoreGraph({ graph: { trend, line, reorderLine }, top }: { graph: ReturnType<typeof graphOf>; top: number }) {
  const { width, height, pad } = GRAPH;
  const x = (day: number) => pad + ((day + 27) / 28) * (width - pad * 2); // 27 日前の朝から、今日の終わりまで
  const y = (units: number) => height - pad - (units / top) * (height - pad * 2);
  const points = line.map((point) => `${x(point.x).toFixed(1)},${y(point.y).toFixed(1)}`).join(" ");
  const empty = emptyDays(trend);
  const last = Date.parse(trend.as_of);
  return (
    <svg role="img" aria-label={`${trend.store_name}の直近 28 日の在庫。切れた日は ${empty.length} 日`} width={width} height={height} className="block">
      <polygon points={`${x(line[0]?.x ?? 0)},${y(0)} ${points} ${x(1)},${y(0)}`} fill="var(--chart-1)" fillOpacity={0.14} />
      {reorderLine !== undefined && <line data-reorder-line x1={x(-27)} x2={x(1)} y1={y(reorderLine)} y2={y(reorderLine)} stroke="var(--destructive)" strokeWidth={1.25} />}
      <polyline points={points} fill="none" stroke="var(--chart-1)" strokeWidth={1.75} strokeLinejoin="round" />
      {empty.map((day) => (
        <circle key={day.day} cx={x((Date.parse(day.day) - last) / 86_400_000 + 1)} cy={y(0)} r={3} fill="var(--destructive)" />
      ))}
    </svg>
  );
}

/**
 * 在庫の推移のページの「店舗別」（docs/adr/0092-stock-trend-stores.md）。同じ商品の在庫を、全店舗で見比べる。並びは API の順。
 * 店舗を押すと、onSelect に店舗の番号を渡す（別のタブで開く操作は、リンクのまま）
 */
export function StockStores({ trends, selected, onSelect }: { trends: StockTrendResult[]; selected: number; onSelect: (storeId: number) => void }) {
  const graphs = trends.map(graphOf);
  const top = Math.max(1, ...graphs.flatMap(({ line, reorderLine }) => [reorderLine ?? 0, ...line.map((point) => point.y)]));
  const withLine = graphs.some((graph) => graph.reorderLine !== undefined);
  return (
    <>
      <p className="mt-0.5 mb-2 text-[12px] text-muted-foreground">
        機会ロスの大きい順。店舗を押すと、上のグラフが替わります。{withLine && "赤い線は発注点（平均）、"}赤い点は在庫が切れた日。
      </p>
      <Table aria-label="店舗別">
        <TableHeader>
          <TableRow>
            <TableHead className={NAME}>店舗</TableHead>
            <TableHead className={NAME}>欠品リスク</TableHead>
            <TableHead className={NAME}>在庫（直近 28 日）</TableHead>
            <TableHead className={`${NAME} ${NUM}`}>在庫が切れた日</TableHead>
            <TableHead className={`${NAME} ${NUM}`}>今の在庫<br />（個）</TableHead>
            <TableHead className={`${NAME} ${NUM}`}>不足の目安<br />（個）</TableHead>
            <TableHead className={`${NAME} ${NUM}`}>機会ロスの見込み<br />（円）</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {graphs.map((graph) => {
            const { trend } = graph;
            const now = trend.store_id === selected;
            const status = stateOf(trend);
            return (
              <TableRow key={trend.store_id} className={now ? "bg-muted" : undefined}>
                <TableCell className="whitespace-nowrap">
                  <Link
                    href={itemHref(trend.store_id, trend.product_id)}
                    aria-current={now ? "true" : undefined}
                    onNavigate={(event) => {
                      event.preventDefault();
                      onSelect(trend.store_id);
                    }}
                    className={`underline-offset-2 hover:underline ${now ? "font-semibold text-strong" : "text-primary"}`}
                  >
                    {trend.store_name}
                  </Link>
                  {now && <span className="ml-2 text-[12px] text-muted-foreground">表示中</span>}
                </TableCell>
                <TableCell className="whitespace-nowrap">
                  {status ? (
                    <span className={`flex items-center gap-1.5 font-semibold ${status.out ? "text-destructive" : ""}`}>
                      <span className="inline-block size-2 rounded-full" style={{ background: status.color }} />
                      {status.label}
                    </span>
                  ) : (
                    <span className="text-muted-foreground">5% 未満</span>
                  )}
                </TableCell>
                <TableCell className="py-1.5">
                  <StoreGraph graph={graph} top={top} />
                </TableCell>
                <TableCell className={NUM}>{emptyDays(trend).length} 日</TableCell>
                <TableCell className={NUM}>{trend.stock}</TableCell>
                <TableCell className={NUM}>{trend.below_reorder_point ? trend.shortfall : "—"}</TableCell>
                <TableCell className={NUM}>{formatAmount(trend.lost_sales)}</TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </>
  );
}
