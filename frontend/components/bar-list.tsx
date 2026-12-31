"use client";

import { useContext } from "react";
import { Bar as BarSeries, BarChart, LabelList, Rectangle, Text, useChartWidth, XAxis, YAxis, type BarShapeProps } from "recharts";
import { InPanel } from "./result-card";
import { ChartContainer, ChartTooltip, ChartTooltipContent } from "./ui/chart";

export type Bar = { label: string; value: number; text: string };

/** 棒 1 本の高さと、行の間隔を合わせた高さ */
const ROW = 25;

// 文字の幅の見積もり（13px。全角は 13px、半角は 7.5px）
const textWidth = (text: string) => [...text].reduce((width, char) => width + (char.charCodeAt(0) < 128 ? 7.5 : 13), 0);

/** 名前は、左にそろえる。長いときは折り返す。Text は、色を style に書くので、class でなく fill で渡す */
function Name({ y, payload, width }: { y?: number | string; payload?: { value: string }; width: number }) {
  return (
    <Text x={0} y={Number(y)} width={width} verticalAnchor="middle" fill="var(--foreground)">
      {payload?.value}
    </Text>
  );
}

/** 値は、グラフの右の端にそろえる */
function Value({ y, height, value }: { y?: number | string; height?: number | string; value?: unknown }) {
  const width = useChartWidth() ?? 0;
  return (
    <text x={width} y={Number(y) + Number(height) / 2} textAnchor="end" dominantBaseline="central" className="fill-foreground tabular-nums">
      {String(value)}
    </text>
  );
}

function NamedBar(props: BarShapeProps) {
  const bar = props.payload as Bar;
  return (
    <g data-bar={`${bar.label} ${bar.text}`}>
      <Rectangle {...props} />
    </g>
  );
}

/** 横向きの棒グラフ。長い名前が並ぶときに使う。値は棒の右に書く */
export function BarList({ name, title, bars, max }: { name: string; title?: string; bars: Bar[]; max?: number }) {
  const inPanel = useContext(InPanel);
  const top = max ?? Math.max(...bars.map((bar) => bar.value), 0);
  // 会話のパネル（幅 440px）では、名前と値の間に棒を置けないので、棒を下の行に置く
  if (inPanel)
    return (
      <div className="flex flex-col gap-2 text-[12px]" role="img" aria-label={name}>
        {title && <div className="text-[13px] font-bold">{title}</div>}
        {bars.map((bar) => (
          <div key={bar.label} className="flex flex-col gap-0.5">
            <span className="flex justify-between gap-3 leading-[18px] text-foreground">
              <span className="truncate" title={bar.label}>
                {bar.label}
              </span>
              <span className="whitespace-nowrap tabular-nums">{bar.text}</span>
            </span>
            <span className="h-1.5 min-w-0.5 rounded-r-[2px] bg-chart-1" style={{ width: `${top > 0 ? (bar.value / top) * 100 : 0}%` }} />
          </div>
        ))}
      </div>
    );
  const nameWidth = Math.ceil(Math.min(220, Math.max(120, ...bars.map((bar) => textWidth(bar.label) + 8))));
  const valueWidth = Math.ceil(Math.max(120, ...bars.map((bar) => textWidth(bar.text) + 8)));
  return (
    <div className="flex flex-col gap-1.5" role="img" aria-label={name}>
      {title && <div className="mb-1 text-[13px] font-bold">{title}</div>}
      <ChartContainer config={{ value: { label: name, color: "var(--chart-1)" } }} className="aspect-auto w-full justify-start text-[12px]" style={{ height: bars.length * ROW }}>
        <BarChart data={bars} layout="vertical" accessibilityLayer={false} margin={{ top: 0, right: valueWidth + 12, bottom: 0, left: 0 }}>
          <XAxis type="number" domain={[0, top > 0 ? top : 1]} hide />
          <YAxis type="category" dataKey="label" interval={0} width={nameWidth + 12} tickLine={false} axisLine={false} tick={<Name width={nameWidth} />} />
          <ChartTooltip
            cursor={{ fill: "var(--tag)" }}
            isAnimationActive={false}
            content={<ChartTooltipContent formatter={(_value, _name, item) => <span>{(item.payload as Bar).text}</span>} />}
          />
          <BarSeries dataKey="value" fill="var(--color-value)" barSize={13} radius={[0, 4, 4, 0]} isAnimationActive={false} shape={NamedBar}>
            <LabelList dataKey="text" content={<Value />} />
          </BarSeries>
        </BarChart>
      </ChartContainer>
    </div>
  );
}
