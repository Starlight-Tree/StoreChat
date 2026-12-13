import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { Chat } from "@/components/chat";
import { EMAIL_COOKIE, SIGN_IN_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// S-02 質問。トークンが本物かは、質問を送ったときに API が確かめる
export default async function QuestionPage() {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  // Google の人にだけ、共用の注意書きを出さない（ADR-0030）。Cookie が無いときは、共用の注意書きを出す
  const googleSignIn = store.get(SIGN_IN_COOKIE)?.value === "google";
  return <Chat email={store.get(EMAIL_COOKIE)?.value} googleSignIn={googleSignIn} />;
}
