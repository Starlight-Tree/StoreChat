import { NextResponse } from "next/server";
import { TOKEN_COOKIE } from "@/lib/session";

// ログアウト。トークンの入った Cookie を捨てる
export async function POST() {
  const done = new NextResponse(null, { status: 204 });
  done.cookies.delete(TOKEN_COOKIE);
  return done;
}
