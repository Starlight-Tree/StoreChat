"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState, useTransition } from "react";
import type { ConversationList, ConversationSummary, MonthlyReport } from "@/lib/api";
import { reportMonthLabel } from "@/lib/format";
import { DownloadIcon } from "./icons";
import { ReportPanel, TABS, TabList, type TabId } from "./report-tabs";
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
  const [tab, setTab] = useState<TabId>("sales");
  const [past, setPast] = useState<ConversationSummary[]>();

  // 開いたときの #products などから、タブを選ぶ。読めなくても、質問の画面には行ける
  useEffect(() => {
    const fromHash = TABS.find((item) => item.id === location.hash.slice(1));
    if (fromHash) setTab(fromHash.id);
    void (async () => {
      try {
        const response = await fetch("/api/conversations");
        if (response.ok) setPast(((await response.json()) as ConversationList).conversations);
      } catch {}
    })();
  }, []);

  const query = (month: string, store: string) => {
    const params = new URLSearchParams({ month });
    if (store) params.set("store_id", store);
    return `?${params}`;
  };
  const selectedStore = report?.scope ? String(report.scope.store_id) : "";

  function go(month: string, store: string) {
    startTransition(() => router.push(`/reports${query(month, store)}${location.hash}`));
  }

  function choose(next: TabId) {
    setTab(next);
    history.replaceState(null, "", `#${next}`);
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
        ready
        busy={false}
        onNew={() => router.push("/")}
        onOpen={(id) => router.push(`/?c=${id}`)}
        onLogout={() => void logout()}
      />
      <main className="min-w-0 flex-1 px-8 pt-6 pb-10 max-md:px-4" aria-busy={pending}>
        <div className="mx-auto max-w-[66rem]">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">月次の集計</h1>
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
          {report ? (
            <div className={pending ? "opacity-60 transition-opacity" : undefined}>
              <TabList tab={tab} onTab={choose} />
              <ReportPanel tab={tab} report={report} />
            </div>
          ) : (
            <p role="alert" className="mt-6 rounded-md border border-border bg-card px-4 py-3 text-[14px] text-body">
              {problem}
            </p>
          )}
          <p className="mt-6 text-center text-[12.5px] text-muted-foreground">データはすべて架空のサンプルです。</p>
        </div>
      </main>
    </div>
  );
}
