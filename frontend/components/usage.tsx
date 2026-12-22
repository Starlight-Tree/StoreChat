"use client";

import { useRouter } from "next/navigation";
import type { UsageDay, UsageTotals } from "@/lib/api";
import { dayLabel, formatAmount } from "@/lib/format";
import { AppShell } from "./app-shell";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

type Props = {
  email?: string;
  displayName?: string;
  canRename?: boolean;
  canSeeUsage?: boolean;
  /** 読めたときの合計。読めなかったときは、problem に理由 */
  totals?: UsageTotals;
  problem?: string;
};

const NUM = "text-right tabular-nums whitespace-nowrap";
const HEAD = "whitespace-nowrap";

const yen = (value: number) => `${value.toFixed(2)} 円`;

// 数の帯の 1 つ。レポートの指標と同じ形（名前・数・補足）
function Figure({ label, value, note }: { label: string; value: string; note: string }) {
  return (
    <div>
      <span className="block text-[12.5px] text-muted-foreground">{label}</span>
      <span className="block text-[1.5rem] leading-[1.3] font-bold whitespace-nowrap text-strong tabular-nums">{value}</span>
      <span className="block min-h-[1.2em] text-[12.5px] text-muted-foreground">{note}</span>
    </div>
  );
}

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
export function Usage({ email, displayName, canRename, canSeeUsage, totals, problem }: Props) {
  const router = useRouter();
  return (
    <AppShell
      email={email}
      displayName={displayName}
      canRename={canRename}
      canSeeUsage={canSeeUsage}
      page="usage"
      ready
      busy={false}
      onNew={() => router.push("/")}
      onOpen={(id) => router.push(`/?c=${id}`)}
    >
      <main className="flex min-w-0 flex-1 flex-col px-8 pt-6 max-md:px-4">
        <div className="mx-auto w-full max-w-[66rem] flex-1 pb-4">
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
                <Figure label="AI の費用" value={yen(totals.today.cost_yen)} note={`上限 ${formatAmount(totals.today.cost_limit_yen)} 円`} />
                <Figure label="ガイドの答え" value={`${formatAmount(totals.today.guide_answers)} 回`} note={`上限 ${formatAmount(totals.today.guide_limit)} 回`} />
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
                <p className="mt-3 text-[12.5px] text-muted-foreground">
                  使った人 = その日に質問かガイドを使った人の数。答えた・聞き返し・案内・断った・失敗は、文章の質問の数（利用上限で断った分は「断った」）。
                </p>
              </div>
            </>
          )}
        </div>
      </main>
    </AppShell>
  );
}
