import { Rectangle, type BarShapeProps } from "recharts";

/** グラフの棒。組の名前と値（データの bar。「切り口 金額円」）を、要素にも持たせる（表や数字と照らせるように） */
export function NamedBar(props: BarShapeProps) {
  return (
    <g data-bar={(props.payload as { bar: string }).bar}>
      <Rectangle {...props} />
    </g>
  );
}
