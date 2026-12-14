import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// S-02 質問。トークンが本物かは、質問を送ったときに API が確かめる
export default async function QuestionPage() {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  return <Chat email={store.get(EMAIL_COOKIE)?.value} />;
}
