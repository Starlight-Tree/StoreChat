import type { ExplorationColumn, ExplorationResult } from "@/lib/api";
import { formatAmount } from "@/lib/format";
import { CARD, DataTable, NOTE_BOX } from "./result-card";

/** 桁を区切らない数の列（「2,026 年」にしない）。列の名前は AI が付けるので、名前の終わりで見分ける */
const PLAIN_NUMBER = /(年|番号|ID)$/i;

/** API が返す行の上限（openapi.yaml の ExplorationResult） */
const MAX_ROWS = 200;

const decimals = new Intl.NumberFormat("ja-JP", { maximumFractionDigits: 2 });

/** 表に出す文字。小数は 2 桁まで */
function cell(value: string, column: ExplorationColumn): string {
  if (value === "") return "—";
  if (column.type === "boolean") return value === "true" ? "はい" : "いいえ";
  if (column.type !== "number" || Number.isNaN(Number(value))) return value;
  if (PLAIN_NUMBER.test(column.name)) return value;
  return Number.isInteger(Number(value)) ? formatAmount(Number(value)) : decimals.format(Number(value));
}

/** AI が SQL を書いて調べた表（docs/adr/0072-bigquery-fallback.md）。確かめていない印と、使った SQL を必ず出す。グラフと CSV は出さない。 */
export function ExplorationResultView({ result }: { result: ExplorationResult }) {
  return (
    <div className={`${CARD} pt-4`}>
      <p className="w-fit rounded-full border border-border bg-tag px-3 py-0.5 text-[12px] font-bold">確かめていない答え</p>
      <DataTable
        columns={result.columns.map((column) => ({ title: column.name, number: column.type === "number" }))}
        rows={result.rows.map((row) => row.map((value, i) => cell(value, result.columns[i]!)))}
        csv={false}
      />
      {result.truncated && <p className="text-[13px] text-body">行が多いので、初めの {MAX_ROWS} 行だけを出しています。</p>}
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        <span>
          期間: {result.period.from} 〜 {result.period.to}
        </span>
      </div>
      <details className="text-[13px]">
        <summary className="w-fit cursor-pointer py-1 text-muted-foreground hover:text-foreground">使った SQL</summary>
        <pre className="mt-2 rounded-md bg-background px-4 py-3 font-mono text-[12px] leading-[1.7] wrap-anywhere whitespace-pre-wrap">{result.sql}</pre>
      </details>
    </div>
  );
}
