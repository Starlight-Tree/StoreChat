import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { TOKEN_COOKIE } from "@/lib/session";

// S-02 質問。トークンが本物かは、質問を送ったときに API が確かめる
export default async function QuestionPage() {
  if (!(await cookies()).has(TOKEN_COOKIE)) redirect("/login");
  return <Chat />;
}
