import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { PreferencesPage } from "@/components/preferences";
import type { HomeMetrics, Preferences } from "@/lib/api";
import { readHomeMetrics, readPreferences } from "@/lib/backend";
import { accountFrom, TOKEN_COOKIE } from "@/lib/session";

// 覚えている設定（C-20。docs/adr/0077-remembered-answers.md）。ログインした本人の分だけを、API から読んで出す
export default async function Page() {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const [response, metrics] = await Promise.all([readPreferences(), readHomeMetrics()]);
  if (!response || response.status === 401) redirect("/login");
  const account = accountFrom(store);
  if (!response.ok) return <PreferencesPage {...account} problem="覚えている設定を読めませんでした。少し待って、もう一度開いてください。" />;
  const tracked = metrics?.ok ? ((await metrics.json()) as HomeMetrics).metrics : undefined;
  return <PreferencesPage {...account} initial={(await response.json()) as Preferences} tracked={tracked} />;
}
