import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { isConversationId } from "@/lib/conversation-url";
import { accountFrom, TOKEN_COOKIE } from "@/lib/session";

// S-02 質問（会話のページ。docs/adr/0086-conversation-page.md）。会話の中身は、画面が URL の番号で読む。
// 番号の形でなければ、最初の画面へ送る。トークンが本物かは、会話を読むときに API が確かめる
export default async function ConversationPage({ params }: { params: Promise<{ id: string }> }) {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const { id } = await params;
  if (!isConversationId(id)) redirect("/");
  return <Chat {...accountFrom(store)} />;
}
