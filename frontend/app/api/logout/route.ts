import { NextResponse } from "next/server";
import { SESSION_COOKIES } from "@/lib/session";

// ログアウト。トークン・メールアドレス・表示名・入り方の Cookie を捨てる
export async function POST() {
  const done = new NextResponse(null, { status: 204 });
  for (const name of SESSION_COOKIES) done.cookies.delete(name);
  return done;
}
