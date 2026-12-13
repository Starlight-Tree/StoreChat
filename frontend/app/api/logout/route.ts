import { NextResponse } from "next/server";
import { EMAIL_COOKIE, SIGN_IN_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// ログアウト。トークン・メールアドレス・ログインの方法の Cookie を捨てる
export async function POST() {
  const done = new NextResponse(null, { status: 204 });
  done.cookies.delete(TOKEN_COOKIE);
  done.cookies.delete(EMAIL_COOKIE);
  done.cookies.delete(SIGN_IN_COOKIE);
  return done;
}
