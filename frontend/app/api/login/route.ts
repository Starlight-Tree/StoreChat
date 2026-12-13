import { NextResponse } from "next/server";
import type { LoginResponse } from "@/lib/api";
import { badRequest, postToApi, readJsonBody, relay, unreachable } from "@/lib/backend";
import { EMAIL_COOKIE, SIGN_IN_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// ログインして、得たトークンを Cookie に入れる。中継だけ（人の確認は API がする。docs/adr/0029-identity-platform-login.md）。
// トークンは、ブラウザのプログラムに渡さない（ADR-0007）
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

  const { token, email, sign_in, expires_at } = (await response.json()) as LoginResponse;
  const done = new NextResponse(null, { status: 204 });
  const options = { httpOnly: true, secure: true, sameSite: "strict", path: "/", expires: new Date(expires_at) } as const;
  done.cookies.set(TOKEN_COOKIE, token, options);
  done.cookies.set(EMAIL_COOKIE, email, options);
  done.cookies.set(SIGN_IN_COOKIE, sign_in, options);
  return done;
}
