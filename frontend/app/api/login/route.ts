import { NextResponse } from "next/server";
import type { LoginResponse } from "@/lib/api";
import { badRequest, postToApi, readJsonBody, relay, unreachable } from "@/lib/backend";
import { EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// 送られたメールアドレス。左下の表示にだけ使う
function emailOf(body: string): string | undefined {
  try {
    const { email } = JSON.parse(body) as { email?: unknown };
    return typeof email === "string" && email.length <= 254 ? email : undefined;
  } catch {
    return undefined;
  }
}

// ログインして、得たトークンを Cookie に入れる。トークンは、ブラウザのプログラムに渡さない（ADR-0007）
export async function POST(request: Request) {
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();

  let response: Response;
  try {
    response = await postToApi("/login", body);
  } catch {
    return unreachable();
  }
  if (!response.ok) return relay(response);

  const { token, expires_at } = (await response.json()) as LoginResponse;
  const done = new NextResponse(null, { status: 204 });
  const options = { httpOnly: true, secure: true, sameSite: "strict", path: "/", expires: new Date(expires_at) } as const;
  done.cookies.set(TOKEN_COOKIE, token, options);
  const email = emailOf(body);
  if (email) done.cookies.set(EMAIL_COOKIE, email, options);
  return done;
}
