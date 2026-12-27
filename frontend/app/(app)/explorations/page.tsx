import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Explorations } from "@/components/explorations";
import type { ExplorationReviewList } from "@/lib/api";
import { readExplorations } from "@/lib/backend";
import { accountFrom, TOKEN_COOKIE } from "@/lib/session";

// 調べた質問（D-22）。採用できる人だけのページ（docs/adr/0075-adopted-queries.md）。ほかの人の質問の文が出る。
// 使えるかは API が決める（ほかの人は 403）。Cookie の印は、メニューの出し分けだけに使う
export default async function ExplorationsPage() {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const response = await readExplorations();
  if (!response || response.status === 401) redirect("/login");
  const account = accountFrom(store);
  if (response.ok) return <Explorations {...account} initial={((await response.json()) as ExplorationReviewList).explorations} />;
  const problem =
    response.status === 403 ? "調べた質問を見られるのは、決められたアカウントだけです。" : "調べた質問を読めませんでした。少し待って、もう一度開いてください。";
  return <Explorations {...account} problem={problem} />;
}
