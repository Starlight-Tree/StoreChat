"use client";

import { Bar as BarSeries, BarChart, Rectangle, Text, XAxis, YAxis, type BarShapeProps } from "recharts";
import { formatGrowth } from "@/lib/format";
import { ChartContainer } from "./ui/chart";

/** 横棒 1 本。last は前の年の値、growth は前年比（どちらも、比べられないときは入れない） */
export type RankingBar = { label: string; value: number; text: string; last?: number; growth?: number };

/** 棒 1 本の行の高さの下限。区画が高いときは、行の間を広げる（globals.css の .home-bars） */
const ROW = 36;
const NAME = 92;
const VALUE = 88;
const GROWTH = 68;

/** 名前は、左にそろえる。Text は、色を style に書くので、class でなく fill で渡す */
const Name = ({ y, payload }: { y?: number | string; payload?: { value: string } }) => (
  <Text x={0} y={Number(y)} width={NAME - 8} verticalAnchor="middle" fill="var(--foreground)">
    {payload?.value}
  </Text>
);

/** 棒（値の分だけ濃い色）・前の年の位置の印・値・前年比。いちばん落ちた所の前年比には、地を敷く */
const shapeOf = (worst: number | undefined, compared: boolean) =>
  function Row({ x, y, width, height, payload, background }: BarShapeProps) {
    const bar = payload as RankingBar;
    const [left, top, tall] = [Number(x), Number(y), Number(height)];
    const middle = top + tall / 2;
    const track = Number(background?.width);
    const end = left + track; // 棒の欄の右の端
    const unit = bar.value > 0 ? Number(width) / bar.value : 0;
    const growth = formatGrowth(bar.growth);
    const right = end + 12 + VALUE + (compared ? GROWTH : 0);
    return (
      <g data-bar={`${bar.label} ${bar.text}`}>
        <Rectangle x={left} y={top} width={track} height={tall} radius={4} className="fill-muted" />
        <Rectangle x={left} y={top} width={Number(width)} height={tall} radius={[0, 4, 4, 0]} fill="url(#ranking-fill)" />
        {bar.last !== undefined && unit > 0 && <rect data-last x={left + bar.last * unit - 1} y={top - 4} width={2} height={tall + 8} className="fill-strong" />}
        <text x={end + 12 + VALUE} y={middle} textAnchor="end" dominantBaseline="central" className="fill-strong font-semibold tabular-nums">
          {bar.text}
        </text>
        {compared && (
          <>
            {bar.growth !== undefined && bar.growth === worst && <rect data-worst x={right - 58} y={middle - 12} width={58} height={24} rx={12} className="fill-down/15" />}
            <text x={right - 8} y={middle} textAnchor="end" dominantBaseline="central" className={`font-semibold tabular-nums ${growth.startsWith("+") ? "fill-up" : growth.startsWith("-") ? "fill-down" : "fill-muted-foreground"}`}>
              {growth}
            </text>
          </>
        )}
      </g>
    );
  };

/** 前の年と比べられる棒が、1 つでもあるか */
export const isCompared = (bars: RankingBar[]) => bars.some((bar) => bar.growth !== undefined);

/** 最初の画面の横棒（docs/adr/0070-home-grid.md）。大きい順に、値と、前の年の位置・前年比を出す。前の年の値が 1 つもないとき（店長のカテゴリ別など）は、値だけ */
export function RankingBars({ name, bars }: { name: string; bars: RankingBar[] }) {
  const compared = isCompared(bars);
  const top = Math.max(...bars.flatMap((bar) => [bar.value, bar.last ?? 0]), 1);
  const falls = bars.flatMap((bar) => (bar.growth !== undefined && formatGrowth(bar.growth).startsWith("-") ? [bar.growth] : []));
  const worst = falls.length > 1 ? Math.min(...falls) : undefined;
  return (
    <div className="flex flex-col" role="img" aria-label={name}>
      <ChartContainer config={{ value: { label: name, color: "var(--chart-1)" } }} className="aspect-auto w-full justify-start text-[13.5px]" style={{ height: bars.length * ROW }}>
        <BarChart data={bars} layout="vertical" accessibilityLayer={false} margin={{ top: 0, right: 12 + VALUE + (compared ? GROWTH : 0), bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id="ranking-fill" x1="0" x2="1" y1="0" y2="0">
              <stop offset="0" stopColor="color-mix(in srgb, var(--chart-1) 58%, var(--card))" />
              <stop offset="1" stopColor="var(--chart-1)" />
            </linearGradient>
          </defs>
          <XAxis type="number" domain={[0, top]} hide />
          <YAxis type="category" dataKey="label" interval={0} width={NAME} tickLine={false} axisLine={false} tick={<Name />} />
          <BarSeries dataKey="value" barSize={18} isAnimationActive={false} shape={shapeOf(worst, compared)} />
        </BarChart>
      </ChartContainer>
    </div>
  );
}
