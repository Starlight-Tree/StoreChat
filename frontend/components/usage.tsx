"use client";

import type { UsageDay, UsageTotals } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import type { Account } from "@/lib/session";
import { PageShell } from "./app-shell";
import { Definition, KpiBody } from "./report-parts";
import { HEAD, NUM } from "./table-classes";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

type Props = Account & {
  /** 読めたときの合計。読めなかったときは、problem に理由 */
  totals?: UsageTotals;
  problem?: string;
};

const yen = (value: number) => `${value.toFixed(2)} 円`;

function Row({ day }: { day: UsageDay }) {
  return (
    <TableRow>
      <TableCell className="whitespace-nowrap">{dayLabel(day.day)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.users)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.answered)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.clarified)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.refused)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.failed)}</TableCell>
      <TableCell className={NUM}>{formatAmount(day.guide_answers)}</TableCell>
      <TableCell className={NUM}>{yen(day.cost_yen)}</TableCell>
    </TableRow>
  );
}

/** 利用状況のページ（本部だけ）。左の欄は質問の画面と同じ。出すのは全員の合計だけで、人ごとの値・メールアドレス・質問の文は出さない */
export function Usage({ totals, problem, ...account }: Props) {
  return (
    <PageShell
      {...account}
      page="usage"
    >
      <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">利用状況</h1>
      {problem && (
        <p role="alert" className="mt-4 text-[14px] text-body">
          {problem}
        </p>
      )}
      {totals && (
        <>
          <p className="mt-0.5 text-[13px] text-muted-foreground">全員の合計です。日付は日本時間です。</p>
          <section aria-label="今日" className="mt-[1.1rem] flex flex-wrap gap-x-10 gap-y-3 border-b border-border pb-2.5">
            <div>
              <KpiBody label="AI の費用" value={yen(totals.today.cost_yen)} note={`上限 ${formatAmount(totals.today.cost_limit_yen)} 円`} />
            </div>
            <div>
              <KpiBody label="ガイドの答え" value={`${formatAmount(totals.today.guide_answers)} 回`} note={`上限 ${formatAmount(totals.today.guide_limit)} 回`} />
            </div>
          </section>
          <div className="mt-[1.1rem]">
            <Table aria-label="直近 30 日の利用">
              <TableHeader>
                <TableRow>
                  <TableHead className={HEAD}>日付</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>使った人</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>答えた</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>聞き返し・案内</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>断った</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>失敗</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>ガイドの答え</TableHead>
                  <TableHead className={`${HEAD} ${NUM}`}>AI の費用</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {[...totals.days].reverse().map((day) => (
                  <Row key={day.day} day={day} />
                ))}
              </TableBody>
            </Table>
            <Definition>
              使った人 = その日に質問かガイドを使った人の数。答えた・聞き返し・案内・断った・失敗は、文章の質問の数（利用上限で断った分は「断った」）。
            </Definition>
          </div>
        </>
      )}
    </PageShell>
  );
}
