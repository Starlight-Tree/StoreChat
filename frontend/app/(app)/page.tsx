import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { canRenameFrom, canSeeUsageFrom, displayNameFrom, EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// S-02 質問。トークンが本物かは、質問を送ったときに API が確かめる
// ?c=<会話の番号> は、集計のページの左の欄から、過去の会話を開くとき
// ?q=<質問文> は、レポートの「くわしく質問する」から。入力欄に入れるだけで、送らない（docs/adr/0044-report-summary-line.md）
export default async function QuestionPage({ searchParams }: { searchParams: Promise<{ c?: string; q?: string | string[] }> }) {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const { c, q } = await searchParams;
  const conversation = c && /^[0-9a-f-]{36}$/.test(c) ? c : undefined;
  return (
    <Chat
      email={store.get(EMAIL_COOKIE)?.value}
      displayName={displayNameFrom(store)}
      canRename={canRenameFrom(store)}
      canSeeUsage={canSeeUsageFrom(store)}
      openId={conversation}
      draft={typeof q === "string" ? q : undefined}
    />
  );
}
