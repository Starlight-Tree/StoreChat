import { cookies } from "next/headers";
import { badRequest, postToApi, readJsonBody, relay, unauthorized, unreachable } from "@/lib/backend";
import { SESSION_COOKIES, TOKEN_COOKIE } from "@/lib/session";

// Cookie のトークンを付けて、ガイドで選んだ条件を API に中継する。値の検査は、API がする
export async function POST(request: Request) {
  const token = (await cookies()).get(TOKEN_COOKIE)?.value;
  if (!token) return unauthorized();
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();

  let response: Response;
  try {
    response = await postToApi("/guide", body, token);
  } catch {
    return unreachable();
  }
  const result = await relay(response);
  // 期限切れなどで使えないトークンは捨てる
  if (response.status === 401) {
    for (const name of SESSION_COOKIES) result.cookies.delete(name);
  }
  return result;
}
