import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Reports } from "@/components/reports";
import type { MonthlyReport } from "@/lib/api";
import { readReport } from "@/lib/backend";
import { canRenameFrom, canSeeUsageFrom, displayNameFrom, EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// 集計のページ。毎日の集計（DB の集計テーブル）を、API から読んで出す。?month=2026-11&store_id=1 で月と店舗を選ぶ
export default async function ReportsPage({ searchParams }: { searchParams: Promise<{ month?: string; store_id?: string }> }) {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const response = await readReport(await searchParams);
  if (!response || response.status === 401) redirect("/login");
  const account = { email: store.get(EMAIL_COOKIE)?.value, displayName: displayNameFrom(store), canRename: canRenameFrom(store), canSeeUsage: canSeeUsageFrom(store) };
  if (response.ok) return <Reports {...account} report={(await response.json()) as MonthlyReport} />;
  const problem =
    response.status === 404
      ? "集計がまだありません。毎日の集計が流れると、ここに出ます。"
      : response.status === 400 || response.status === 403
        ? "選んだ月か店舗の集計は、見られません。"
        : "集計を読めませんでした。少し待って、もう一度開いてください。";
  return <Reports {...account} problem={problem} />;
}
