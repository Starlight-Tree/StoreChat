"use client";

import { useEffect } from "react";
import { useXAxisScale, useYAxisScale, ZIndexLayer } from "recharts";

/** 線の上の 1 点（値） */
export type NamedPoint = { x: number; y: number };
type Pixel = { x: number; y: number };
type Name = { text: string; color: string; left: number; baseline: number };
/** グラフの中の、名前を書いた所（px） */
export type Spot = { left: number; top: number; width: number; height: number };

const SIZE = 12;
/** 字の幅（px）の目安。全角は 12、半角は 7、空白と「/」は 4 */
const widthOf = (text: string) => [...text].reduce((sum, char) => sum + ((char.codePointAt(0) ?? 0) > 0xff ? SIZE : char === " " || char === "/" ? 4 : 7), 0);

/** 字の色。線の色のままだと、明るい配色で橙と緑が薄いので、文字の色を混ぜて 4.5:1 以上にする（docs/adr/0070-home-grid.md） */
export const ink = (color: "actual" | "received" | "sold") => `color-mix(in srgb, var(--color-${color}) 65%, var(--foreground))`;

/** 折れ線の、left から right までの高さ（px）。両端は、間を結んで求める */
function heightsBetween(line: Pixel[], left: number, right: number): number[] {
  const heights = line.filter((point) => point.x >= left && point.x <= right).map((point) => point.y);
  for (const edge of [left, right]) {
    line.slice(1).forEach((to, i) => {
      const from = line[i];
      if (from && from.x < to.x && from.x <= edge && edge <= to.x) heights.push(from.y + ((to.y - from.y) * (edge - from.x)) / (to.x - from.x));
    });
  }
  return heights;
}

const overlaps = (a: Name, b: Name) =>
  a.left < b.left + widthOf(b.text) + 4 && b.left < a.left + widthOf(a.text) + 4 && Math.abs(a.baseline - b.baseline) < SIZE + 2;

/**
 * 在庫の推移の大きなグラフの、線のそばに書く名前（docs/adr/0091-past-order-points.md）。凡例の代わり。
 * 入荷は、増えた数を棒の上に書く。前の入荷の数と重なるときは、書かない（カーソルで読める）。「在庫」と「販売実績」は、入荷の数をよけて書く。
 * 「発注点」と「安全在庫」は、水平線のすぐ上か下の、ほかの線・棒・名前といちばん重ならない所に書く
 */
export function TrendNames({ stock, sold, projected, receipts, levels, delivery, top, stockout, onLevels }: {
  stock: NamedPoint[];
  sold: NamedPoint[];
  projected: NamedPoint[];
  /** 入荷した直後の在庫と、入荷の数 */
  receipts: (NamedPoint & { units: number })[];
  /** 水平線（発注点・安全在庫）の高さと名前 */
  levels: { y: number; text: string; color: string }[];
  /** 次に発注できる入庫の所（右端） */
  delivery: number;
  /** 縦軸の上の端 */
  top: number;
  /** 予測で在庫が切れる所と、その日の名前 */
  stockout?: { x: number; text: string };
  /** 水平線の名前を書いた所を、levels の順に知らせる */
  onLevels: (spots: Spot[]) => void;
}) {
  const xOf = useXAxisScale();
  const yOf = useYAxisScale();
  const soldYOf = useYAxisScale("sold");
  if (!xOf || !yOf || !soldYOf) return null;
  const pixels = (points: NamedPoint[], scale = yOf): Pixel[] => points.map((point) => ({ x: xOf(point.x) ?? 0, y: scale(point.y) ?? 0 }));
  const [right, floor, ceiling] = [xOf(delivery) ?? 0, yOf(0) ?? 0, yOf(top) ?? 0];
  const names: Name[] = [];

  const free = (name: Name) => !names.some((other) => overlaps(name, other));

  // 入荷: 増えた数を、棒の上に。初めの 1 つにだけ「入荷」と付ける
  const leftEnd = xOf(stock[0]?.x ?? 0) ?? 0;
  pixels(receipts).forEach((point, i) => {
    const text = `${i === 0 ? "入荷 " : ""}+${receipts[i]?.units ?? 0}`;
    const name = { text, color: ink("received"), left: Math.max(leftEnd, point.x - widthOf(text) / 2), baseline: point.y - 7 };
    if (free(name)) names.push(name);
  });

  // 在庫: 入荷の次の日の、下がっていく線の右上。初めの入荷から順に、空いている所
  const days = new Set(receipts.map((receipt) => receipt.x));
  const falling = pixels(stock.filter((point) => (days.size === 0 || days.has(point.x - 1)) && !days.has(point.x)))
    .map((point) => ({ text: "在庫", color: ink("actual"), left: point.x + 5, baseline: point.y - 6 }));
  const stockName = falling.find(free) ?? falling[0];
  if (stockName) names.push(stockName);

  // 販売実績（累計であることは、軸の名前に書く）: 線の右端の下。入荷の数と重なるときは、1 行ずつ下げる
  const soldLine = pixels(sold, soldYOf);
  const soldEnd = soldLine.at(-1);
  if (soldEnd) {
    const text = "販売実績";
    const left = soldEnd.x - 6 - widthOf(text);
    const below = Math.max(...heightsBetween(soldLine, left, soldEnd.x - 6)) + SIZE + 4;
    const rows = [0, 1, 2, 3].map((row) => ({ text, color: ink("sold"), left, baseline: Math.min(floor - 4, below + row * (SIZE + 2)) }));
    const soldName = rows.find(free) ?? rows[0];
    if (soldName) names.push(soldName);
  }

  // 予測の期間と、切れる日: 点線の上
  const ahead = pixels(projected);
  const start = ahead[0]?.x ?? right;
  if (right - start >= widthOf("予測") + 8) names.push({ text: "予測", color: "var(--muted-foreground)", left: (start + right - widthOf("予測")) / 2, baseline: ceiling + 18 });
  if (stockout) {
    const width = widthOf(stockout.text);
    const x = xOf(stockout.x) ?? 0;
    // 次の朝に入庫が届くと、点線がそこで縦に上がり、点線の上はグラフの上の端になる。縦の線の右に空きがあれば、点のそばに書く
    const besideDot = x + 9;
    const rises = ahead.filter((point) => Math.abs(point.x - x) < 0.5).length > 1;
    if (rises && besideDot + width <= right - 3 && heightsBetween(ahead, besideDot, besideDot + width).every((y) => y < floor - 8 - SIZE)) {
      names.push({ text: stockout.text, color: "var(--color-rop)", left: besideDot, baseline: floor - 6 });
    } else {
      const left = Math.min(x - width / 2, right - 3 - width);
      const nearToday = left < start + 8 ? [(ahead[0]?.y ?? floor) - 2] : []; // 今の在庫の点をよける
      names.push({ text: stockout.text, color: "var(--color-rop)", left, baseline: Math.min(floor - 14, ...heightsBetween(ahead, left, left + width).map((y) => y - 8), ...nearToday.map((y) => y - 8)) });
    }
  }

  // 水平線（発注点・安全在庫）: 線のすぐ上か下で、ほかの線・棒・名前といちばん重ならない所。同じなら、左の、線の上
  const heights = levels.map((level) => yOf(level.y) ?? 0);
  const bars = pixels(receipts).map((point, i) => ({ x: point.x, from: point.y, to: yOf((receipts[i]?.y ?? 0) - (receipts[i]?.units ?? 0)) ?? 0 }));
  const crossings = (name: Name) => {
    const [left, end, upper, lower] = [name.left - 3, name.left + widthOf(name.text) + 3, name.baseline - SIZE, name.baseline + 3];
    const inside = (y: number) => y >= upper && y <= lower;
    const passes = [pixels(stock), soldLine, ahead].filter((line) => {
      const between = heightsBetween(line, left, end);
      return between.some(inside) || (between.some((y) => y < upper) && between.some((y) => y > lower));
    }).length;
    return passes + bars.filter((bar) => bar.x >= left && bar.x <= end && bar.from < lower && bar.to > upper).length + heights.filter(inside).length;
  };
  const spots = levels.flatMap((level, i): Spot[] => {
    const y = heights[i] ?? 0;
    const places: Name[] = [];
    for (let left = leftEnd + 6; left + widthOf(level.text) <= right - 4; left += 4) {
      for (const baseline of [y - 6, y + SIZE + 3]) places.push({ text: level.text, color: level.color, left, baseline });
    }
    const open = places.filter(free).map((name) => ({ name, cost: crossings(name) }));
    const best = open.reduce<(typeof open)[number] | undefined>((chosen, place) => (chosen && chosen.cost <= place.cost ? chosen : place), undefined);
    const name = best?.name ?? places[0];
    if (!name) return [];
    names.push(name);
    return [{ left: name.left, top: name.baseline - SIZE, width: widthOf(name.text), height: SIZE + 4 }];
  });

  return (
    <ZIndexLayer zIndex={2000}>
      <Report spots={spots} onLevels={onLevels} />
      {/* 線と重なっても読めるように、背景の色で縁を付ける */}
      <g className="trend-names" fontSize={SIZE} fontWeight={600} stroke="var(--background)" strokeWidth={3} strokeLinejoin="round" paintOrder="stroke">
        {names.map((name) => (
          <text key={`${name.text}-${name.left}`} x={name.left} y={name.baseline} fill={name.color}>{name.text}</text>
        ))}
      </g>
    </ZIndexLayer>
  );
}

/** 名前の場所が変わったときだけ、グラフの外へ知らせる */
function Report({ spots, onLevels }: { spots: Spot[]; onLevels: (spots: Spot[]) => void }) {
  const key = JSON.stringify(spots);
  useEffect(() => onLevels(JSON.parse(key) as Spot[]), [key, onLevels]);
  return null;
}
