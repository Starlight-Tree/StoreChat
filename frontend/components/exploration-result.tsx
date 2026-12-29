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

/** 使った SQL の枠 */
export const SQL_BOX = "rounded-md bg-background px-4 py-3 font-mono text-[12px] leading-[1.7] wrap-anywhere whitespace-pre-wrap";

/** 調べた表。調べた質問のページ（docs/adr/0075-adopted-queries.md）でも使う */
export function ExplorationTable({ result }: { result: ExplorationResult }) {
  return (
    <>
      <DataTable
        columns={result.columns.map((column) => ({ title: column.name, number: column.type === "number" }))}
        rows={result.rows.map((row) => row.map((value, i) => cell(value, result.columns[i]!)))}
        csv={false}
      />
      {result.truncated && <p className="text-[12px] text-body">行が多いので、初めの {MAX_ROWS} 行だけを出しています。</p>}
    </>
  );
}

const MARK = "w-fit rounded-full border px-3 py-0.5 text-[12px] font-bold";

/** AI が SQL を書いて調べた表（docs/adr/0072-bigquery-fallback.md）。確かめ済みかの印と、使った SQL を必ず出す。グラフと CSV は出さない。 */
export function ExplorationResultView({ result }: { result: ExplorationResult }) {
  const verified = result.verified_question;
  return (
    <div className={`${CARD} pt-4`}>
      {verified ? (
        <p className={`${MARK} border-primary bg-primary text-primary-foreground`}>確かめ済み</p>
      ) : (
        <p className={`${MARK} border-border bg-tag`}>確かめていない答え</p>
      )}
      <ExplorationTable result={result} />
      <div className={NOTE_BOX} role="group" aria-label="根拠">
        <strong>根拠</strong>
        <span>
          期間: {result.period.from} 〜 {result.period.to}
        </span>
        {verified && <span className="wrap-anywhere">確かめた質問: {verified}</span>}
      </div>
      <details className="text-[12px]">
        <summary className="w-fit cursor-pointer py-1 text-muted-foreground hover:text-foreground">使った SQL</summary>
        <pre className={`mt-2 ${SQL_BOX}`}>{result.sql}</pre>
      </details>
    </div>
  );
}
