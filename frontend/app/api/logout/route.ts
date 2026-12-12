import { NextResponse } from "next/server";
import { EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// ログアウト。トークンとメールアドレスの入った Cookie を捨てる
export async function POST() {
  const done = new NextResponse(null, { status: 204 });
  done.cookies.delete(TOKEN_COOKIE);
  done.cookies.delete(EMAIL_COOKIE);
  return done;
}
