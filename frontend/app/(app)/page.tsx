import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { conversationPath, isConversationId } from "@/lib/conversation-url";
import { accountFrom, TOKEN_COOKIE } from "@/lib/session";

// S-02 質問（最初の画面）。トークンが本物かは、質問を送ったときに API が確かめる
// ?q=<質問文> は、レポートの「くわしく質問する」から。入力欄に入れるだけで、送らない（docs/adr/0044-report-summary-line.md）
// ?c=<会話の番号> は、前の形の URL。会話のページ（/c/<会話の番号>）へ送る（docs/adr/0086-conversation-page.md）
export default async function QuestionPage({ searchParams }: { searchParams: Promise<{ c?: string; q?: string | string[] }> }) {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const { c, q } = await searchParams;
  if (c && isConversationId(c)) redirect(conversationPath(c));
  return <Chat {...accountFrom(store)} draft={typeof q === "string" ? q : undefined} />;
}
