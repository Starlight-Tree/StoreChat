import type { ForecastResult } from "@/lib/api";
import { axisFor, dayLabel, formatAmount, formatDecimal } from "@/lib/format";
import { CHART, DataTable, NOTE_BOX, ResultCard } from "./result-card";

const WIDTH = 840;
const HEIGHT = 240;
const LEFT = 44;
const RIGHT = 8;
const TOP = 8;
const BOTTOM = 24;

// 凡例の印（線）。実績は実線、予測は点線
const KEY = "before:mr-1.5 before:inline-block before:h-0 before:w-[22px] before:border-t-2 before:align-[4px] before:content-['']";

/** 直近の実績（実線）と、その先の予測（点線）を 1 本の時間の軸に並べる。 */
function ForecastChart({ result }: { result: ForecastResult }) {
  const points = [
    ...result.actuals.map((day) => ({ date: day.date, value: day.units, predicted: false })),
    ...result.forecasts.map((day) => ({ date: day.date, value: day.predicted_units, predicted: true })),
  ];
  const axis = axisFor(Math.max(...points.map((point) => point.value)));
  const step = (WIDTH - LEFT - RIGHT) / Math.max(points.length - 1, 1);
  const x = (i: number) => LEFT + i * step;
  const y = (value: number) => TOP + (1 - value / axis.max) * (HEIGHT - TOP - BOTTOM);
  const line = (predicted: boolean) =>
    points
      .map((point, i) => ({ ...point, i }))
      .filter((point) => point.predicted === predicted)
      .map((point) => `${x(point.i)},${y(point.value)}`)
      .join(" ");
  const first = result.actuals.length;
  // 予測が 1 日だけだと、予測の始まりと最後が同じ点になる
  const marks = [...new Set([0, first, points.length - 1])];
  const only = result.forecasts.length === 1 ? result.forecasts[0] : undefined;

  return (
    <div className={CHART}>
      <div className="flex gap-5 text-[13px]">
        <span className={`${KEY} before:border-chart-1`}>実績</span>
        <span className={`${KEY} before:border-dashed before:border-chart-2`}>予測</span>
      </div>
      <div className="text-[13px] text-muted-foreground">1 日の販売数（個）</div>
      <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} role="img" aria-label="実績と予測の折れ線グラフ" className="h-auto w-full [&_text]:fill-muted-foreground [&_text]:text-[12px]">
        {axis.ticks.map((tick) => (
          <g key={tick}>
            <line x1={LEFT} x2={WIDTH - RIGHT} y1={y(tick)} y2={y(tick)} className="stroke-border" />
            <text x={LEFT - 8} y={y(tick) + 4} textAnchor="end">
              {formatAmount(tick)}
            </text>
          </g>
        ))}
        {first < points.length && (
          <line x1={x(first) - step / 2} x2={x(first) - step / 2} y1={TOP} y2={HEIGHT - BOTTOM} className="stroke-input" />
        )}
        <polyline points={line(false)} className="actual fill-none stroke-chart-1 stroke-2" />
        <polyline points={line(true)} className="predicted fill-none stroke-chart-2 stroke-2 [stroke-dasharray:6_4]" />
        {/* 点が 1 つの線は描かれないので、丸で示す */}
        {only && <circle cx={x(first)} cy={y(only.predicted_units)} r={4} className="fill-chart-2" />}
        {marks.map((i) => (
          <text key={i} x={x(i)} y={HEIGHT - 6} textAnchor={i === 0 ? "start" : i === points.length - 1 ? "end" : "middle"}>
            {points[i] ? dayLabel(points[i].date) : ""}
          </text>
        ))}
        {/* 点より広い範囲で、値の吹き出しが出る */}
        {points.map((point, i) => (
          <rect key={point.date} x={x(i) - step / 2} y={TOP} width={step} height={HEIGHT - TOP - BOTTOM} className="fill-transparent hover:fill-[color-mix(in_srgb,var(--primary)_10%,transparent)]">
            <title>{`${dayLabel(point.date)} ${point.predicted ? "予測" : "実績"} ${formatAmount(Math.round(point.value))}個`}</title>
          </rect>
        ))}
      </svg>
    </div>
  );
}

export function ForecastResultView({ result }: { result: ForecastResult }) {
  const { accuracy } = result;
  return (
    <ResultCard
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
        "手法: LightGBM",
      ]}
    />
  );
}
