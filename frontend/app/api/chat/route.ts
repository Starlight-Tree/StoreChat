import { cookies } from "next/headers";
import { badRequest, postToApi, readJsonBody, relay, unauthorized, unreachable } from "@/lib/backend";
import { EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// Cookie のトークンを付けて、質問を API に中継する
export async function POST(request: Request) {
  const token = (await cookies()).get(TOKEN_COOKIE)?.value;
  if (!token) return unauthorized();
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();

  let response: Response;
  try {
    response = await postToApi("/chat", body, token);
  } catch {
    return unreachable();
  }
  const result = await relay(response);
  // 期限切れなどで使えないトークンは捨てる
  if (response.status === 401) {
    result.cookies.delete(TOKEN_COOKIE);
    result.cookies.delete(EMAIL_COOKIE);
  }
  return result;
}
