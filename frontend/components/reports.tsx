"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import type { ConversationList, ConversationSummary, MonthlyReport } from "@/lib/api";
import { reportMonthLabel } from "@/lib/format";
import { reportQuestion, reportSummary } from "@/lib/report-summary";
import { DownloadIcon } from "./icons";
import { ReportPanel, VIEWS, type ViewId } from "./report-views";
import { Sidebar } from "./sidebar";
import { Button } from "./ui/button";

type Props = {
  email?: string;
  /** 読めたときの集計。読めなかったときは、problem に理由 */
  report?: MonthlyReport;
  problem?: string;
};

const SELECT = "h-9 rounded-lg border border-input bg-card px-3 text-[14px] text-foreground";

/** 集計のページ（S-xx）。左の欄は質問の画面と同じ。月・店舗を選ぶと、URL（?month=&store_id=）を替えて、画面のサーバーが読み直す */
export function Reports({ email, report, problem }: Props) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [view, setView] = useState<ViewId>("sales");
  const [past, setPast] = useState<ConversationSummary[]>();
  // 読み込み中の行き先（?month=&store_id=）。途中でページを替えても、この行き先を保つ
  const target = useRef("");

  // 表示を URL の #products などに合わせる（開いたとき・戻る/進む・手で書き換えたとき）。読めなくても、質問の画面には行ける
  useEffect(() => {
    const sync = () => setView(VIEWS.find((item) => item.id === location.hash.slice(1))?.id ?? "sales");
    sync();
    window.addEventListener("hashchange", sync);
    window.addEventListener("popstate", sync);
    void (async () => {
      try {
        const response = await fetch("/api/conversations");
        if (response.ok) setPast(((await response.json()) as ConversationList).conversations);
      } catch {}
    })();
    return () => {
      window.removeEventListener("hashchange", sync);
      window.removeEventListener("popstate", sync);
    };
  }, []);

  const query = (month: string, store: string) => {
    const params = new URLSearchParams({ month });
    if (store) params.set("store_id", store);
    return `?${params}`;
  };
  const selectedStore = report?.scope ? String(report.scope.store_id) : "";
  // その月の要点（ADR-0044）。数から決まった型で組む。要る数がなければ、出さない
  const summary = report ? reportSummary(view, report) : null;

  function go(month: string, store: string) {
    target.current = query(month, store);
    startTransition(() => router.push(`/reports${target.current}#${view}`));
  }

  // 左の欄で選んだページへ替える。ふだんは読み直さないので、月と店舗は残る
  function choose(next: ViewId) {
    setView(next);
    window.scrollTo(0, 0);
    if (pending) {
      // 月・店舗の読み込み中。URL だけを書き換えると読み込みが取り消されるので、行き先を付けて移り直す
      startTransition(() => router.push(`/reports${target.current}#${next}`));
    } else if (!report) {
      // 読めなかった画面。条件を外して読み直す
      startTransition(() => {
        router.push(`/reports#${next}`);
        router.refresh();
      });
    } else {
      history.replaceState(null, "", `#${next}`);
    }
  }

  async function logout() {
    await fetch("/api/logout", { method: "POST" });
    window.location.replace("/login");
  }

  return (
    <div className="flex min-h-dvh">
      <Sidebar
        email={email}
        conversations={past}
        page="reports"
        reportView={view}
        reportQuery={report ? query(report.month, selectedStore) : ""}
        onReportView={choose}
        ready
        busy={false}
        onNew={() => router.push("/")}
        onOpen={(id) => router.push(`/?c=${id}`)}
        onLogout={() => void logout()}
      />
      <main className="flex min-w-0 flex-1 flex-col px-8 pt-6 max-md:px-4" aria-busy={pending}>
        <div className="mx-auto w-full max-w-[66rem] flex-1 pb-4">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">月次レポート › {VIEWS.find((item) => item.id === view)?.name}</h1>
              {report && (
                <p className="mt-0.5 text-[13px] text-muted-foreground">
                  {reportMonthLabel(report.month)}・{report.scope ? report.scope.store_name : `全店舗（${report.stores.length} 店舗）`}
                </p>
              )}
            </div>
            {report && (
              <div className="flex items-center gap-2">
                <select aria-label="月" className={SELECT} value={report.month} disabled={pending} onChange={(event) => go(event.target.value, selectedStore)}>
                  {report.months.map((month) => (
                    <option key={month} value={month}>
                      {reportMonthLabel(month)}
                    </option>
                  ))}
                </select>
                {/* 店長は、担当の店舗の 1 つだけなので、選ぶ欄は出さない */}
                {report.choices.length > 1 && (
                  <select aria-label="店舗" className={SELECT} value={selectedStore} disabled={pending} onChange={(event) => go(report.month, event.target.value)}>
                    <option value="">全店舗</option>
                    {report.choices.map((store) => (
                      <option key={store.store_id} value={store.store_id}>
                        {store.store_name}
                      </option>
                    ))}
                  </select>
                )}
                <Button type="button" className="inline-flex h-9 items-center gap-1.5 px-3.5 font-semibold" onClick={() => window.location.assign(`/api/reports/excel${query(report.month, selectedStore)}`)}>
                  <DownloadIcon size={15} />
                  Excel で保存
                </Button>
              </div>
            )}
          </div>
          {report && summary && (
            <p data-summary className={`mt-3 text-[14.5px] leading-[1.6] text-body ${pending ? "opacity-60 transition-opacity" : ""}`}>
              {summary}{" "}
              {/* 質問の画面の入力欄に、質問文を入れるだけ。送るのは利用者 */}
              <Link href={`/?q=${encodeURIComponent(reportQuestion(view, report))}`} className="ml-1 text-[13px] whitespace-nowrap text-primary underline underline-offset-2">
                くわしく質問する
              </Link>
            </p>
          )}
          {report ? (
            <div className={pending ? "opacity-60 transition-opacity" : undefined}>
              <ReportPanel view={view} report={report} />
            </div>
          ) : (
            <p role="alert" className="mt-6 rounded-md border border-border bg-card px-4 py-3 text-[14px] text-body">
              {problem}
            </p>
          )}
        </div>
        {/* 注記は、質問の画面と同じく、画面のいちばん下にいつも出す（中身が長いときは、その上を流れる） */}
        <p className="note sticky bottom-0 z-10 -mx-8 mt-auto bg-background pt-1.5 pb-2.5 text-center text-[12px] text-muted-foreground max-md:-mx-4 dark:text-muted-foreground/80">データはすべて架空のサンプルです。</p>
      </main>
    </div>
  );
}
