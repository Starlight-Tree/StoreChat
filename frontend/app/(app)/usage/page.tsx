import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Usage } from "@/components/usage";
import type { UsageTotals } from "@/lib/api";
import { readUsage } from "@/lib/backend";
import { canRenameFrom, canSeeUsageFrom, displayNameFrom, EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// 利用状況（D-18）。本部だけのページ。全員の合計の利用を、API から読んで出す（docs/adr/0051-role-pages.md）。
// 使えるかは API が決める（店長は 403）。Cookie の役割は、メニューの出し分けだけに使う
export default async function UsagePage() {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const response = await readUsage();
  if (!response || response.status === 401) redirect("/login");
  const account = { email: store.get(EMAIL_COOKIE)?.value, displayName: displayNameFrom(store), canRename: canRenameFrom(store), canSeeUsage: canSeeUsageFrom(store) };
  if (response.ok) return <Usage {...account} totals={(await response.json()) as UsageTotals} />;
  const problem =
    response.status === 403 ? "このページは、本部だけが見られます。" : "利用状況を読めませんでした。少し待って、もう一度開いてください。";
  return <Usage {...account} problem={problem} />;
}
