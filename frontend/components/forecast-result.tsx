import { CartesianGrid, Line, LineChart, ReferenceLine, XAxis, YAxis } from "recharts";
import type { ForecastResult } from "@/lib/api";
import { axisFor, dayLabel, formatAmount, formatDecimal } from "@/lib/format";
import { CHART, DataTable, NOTE_BOX, ResultCard } from "./result-card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "./ui/chart";

// 凡例の印（線）。実績は実線、予測は点線
const KEY = "before:mr-1.5 before:inline-block before:h-0 before:w-[22px] before:border-t-2 before:align-[4px] before:content-['']";

const CONFIG: ChartConfig = {
  actual: { label: "実績", color: "var(--chart-1)" },
  predicted: { label: "予測", color: "var(--chart-2)" },
};

/** 直近の実績（実線）と、その先の予測（点線）を 1 本の時間の軸に並べる。 */
function ForecastChart({ result }: { result: ForecastResult }) {
  const points = [
    ...result.actuals.map((day) => ({ date: day.date, actual: day.units, predicted: undefined })),
    ...result.forecasts.map((day) => ({ date: day.date, actual: undefined, predicted: day.predicted_units })),
  ];
  const axis = axisFor(Math.max(...points.map((point) => point.actual ?? point.predicted ?? 0)));
  const first = result.actuals.length;
  // 予測が 1 日だけだと、予測の始まりと最後が同じ点になる
  const marks = [...new Set([0, first, points.length - 1])].flatMap((i) => (points[i] ? [points[i].date] : []));
  // 点が 1 つの線は描かれないので、丸で示す
  const only = result.forecasts.length === 1;

  return (
    <div className={CHART}>
      <div className="flex gap-5 text-[12px]">
        <span className={`${KEY} before:border-chart-1`}>実績</span>
        <span className={`${KEY} before:border-dashed before:border-chart-2`}>予測</span>
      </div>
      <div className="text-[12px] text-muted-foreground">1 日の販売数（個）</div>
      <div role="img" aria-label="実績と予測の折れ線グラフ">
        <ChartContainer config={CONFIG} className="aspect-[7/2] w-full in-data-panel:aspect-[2/1]">
          <LineChart data={points} accessibilityLayer={false} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--border)" />
            <XAxis dataKey="date" ticks={marks} interval={0} height={22} padding={{ left: 16, right: 16 }} tickLine={false} axisLine={false} tickFormatter={dayLabel} />
            <YAxis width={48} domain={[0, axis.max]} ticks={axis.ticks} tickLine={false} axisLine={false} tickFormatter={(tick: number) => formatAmount(tick)} />
            {first < points.length && <ReferenceLine x={points[first]?.date} position="start" stroke="var(--input)" />}
            <ChartTooltip
              isAnimationActive={false}
              content={
                <ChartTooltipContent
                  labelFormatter={(_label, payload) => dayLabel((payload[0]?.payload as { date: string }).date)}
                  formatter={(value, name) => (
                    <span>
                      {CONFIG[String(name)]?.label} {formatAmount(Math.round(Number(value)))}個
                    </span>
                  )}
                />
              }
            />
            <Line className="actual" dataKey="actual" stroke="var(--color-actual)" strokeWidth={2} dot={false} isAnimationActive={false} />
            <Line
              className="predicted"
              dataKey="predicted"
              stroke="var(--color-predicted)"
              strokeWidth={2}
              strokeDasharray="6 4"
              dot={only ? { r: 4, fill: "var(--color-predicted)" } : false}
              isAnimationActive={false}
            />
          </LineChart>
        </ChartContainer>
      </div>
    </div>
  );
}

export function ForecastResultView({ result }: { result: ForecastResult }) {
  const { accuracy } = result;
  return (
    <ResultCard
      rows={result.actuals.length + result.forecasts.length}
      empty={result.forecasts.length === 0}
      chart={<ForecastChart result={result} />}
      table={
        <DataTable
          columns={[{ title: "日付" }, { title: "区分" }, { title: "販売数（個）", number: true }]}
          rows={[
            ...result.actuals.map((day) => [day.date, "実績", formatAmount(day.units)]),
            ...result.forecasts.map((day) => [day.date, "予測", formatDecimal(day.predicted_units, 1)]),
          ]}
        />
      }
      note={
        accuracy && (
          <div className={NOTE_BOX} role="group" aria-label="予測の当たり具合">
            <strong>当たり具合</strong>
            {/* 当たり具合は、全店舗の合計でだけ測っている */}
            <span>
              {result.store ? "この商品の誤差（全店舗の合計で測定）" : "この予測の誤差"}: {formatDecimal(accuracy.score)}
            </span>
            <span>7 日前の値を使う場合: {formatDecimal(accuracy.baseline_score)}</span>
            <span>小さいほど当たります（{accuracy.period.from} 〜 {accuracy.period.to} で比較）</span>
          </div>
        )
      }
      basis={[
        `商品: ${result.product.product_name}`,
        `店舗: ${result.store?.store_name ?? "全店舗の合計"}`,
        `実績: ${result.trained_until} まで`,
        // 行事の時期だけ扱う商品は、別の作り方（docs/adr/0079-event-order-deadline.md）
        result.method === "event_aligned" ? "手法: 去年までの同じ行事にそろえた平均" : "手法: LightGBM",
      ]}
    />
  );
}
