import { NextResponse } from "next/server";
import type { LoginResponse } from "@/lib/api";
import { badRequest, postToApi, readJsonBody, relay, unreachable } from "@/lib/backend";
import { TOKEN_COOKIE } from "@/lib/session";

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
  done.cookies.set(TOKEN_COOKIE, token, {
    httpOnly: true,
    secure: true,
    sameSite: "strict",
    path: "/",
    expires: new Date(expires_at),
  });
  return done;
}
