// 表の並べ替えと CSV。値は、画面に出している文字（"2,600"・"1,234円"・"-2.3%"・"—"）をそのまま使う。

export type Column = { title: string; number?: boolean };

/** 値がないときの印 */
const NONE = "—";

/** 質問が、表を頼んでいるか（「表にして」「表で」「表形式」）。「表示して」「代表」は、表のことではない。 */
export const asksForTable = (question: string) => /(?<![代発公])表(に|で|形式)/.test(question);

// 文字の中の数は、数として比べる（"2026年9月" は "2026年10月" より前）
const words = new Intl.Collator("ja", { numeric: true });

const toNumber = (text: string) => Number(text.replace(/[,円%±]/g, ""));

/** rows を index の列で並べ替える。値のない行は、どちらの向きでも最後。 */
export function sortRows(rows: string[][], index: number, number: boolean, descending: boolean): string[][] {
  return [...rows].sort((a, b) => {
    const x = a[index] ?? NONE;
    const y = b[index] ?? NONE;
    if (x === NONE || y === NONE) return Number(x === NONE) - Number(y === NONE);
    const order = number ? toNumber(x) - toNumber(y) : words.compare(x, y);
    return descending ? -order : order;
  });
}

const quote = (value: string) => (/[",\r\n]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value);

/** 表を CSV にする。数の列は、桁区切りと「円」と「±」を外し、表計算で計算できるようにする。 */
export function toCsv(columns: Column[], rows: string[][]): string {
  const cells = rows.map((row) =>
    row.map((cell, i) => (columns[i]?.number ? (cell === NONE ? "" : cell.replace(/[,円±]/g, "")) : cell)),
  );
  const lines = [columns.map((column) => column.title), ...cells];
  // 先頭の BOM がないと、Excel で日本語が化ける
  return `﻿${lines.map((line) => `${line.map(quote).join(",")}\r\n`).join("")}`;
}
