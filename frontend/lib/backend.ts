// 画面のサーバーから API を呼ぶ。中継する先は、環境変数 API_URL と、下の経路だけ。
// ブラウザから届いた URL へは送らない（docs/adr/0002-architecture.md）。
import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import type { Error as ApiError } from "@/lib/api";
import { EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

type Path = "/login" | "/chat" | "/guide";
type ReadPath = "/conversations" | `/conversations/${string}` | "/catalog";

const apiUrl = (path: Path | ReadPath) => new URL(path, process.env.API_URL ?? "http://localhost:8080");

export function postToApi(path: Path, body: string, token?: string): Promise<Response> {
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (token) headers.Authorization = `Bearer ${token}`;
  return fetch(apiUrl(path), {
    method: "POST",
    headers,
    body,
    cache: "no-store",
    redirect: "error",
    signal: AbortSignal.timeout(55_000),
  });
}

/** Cookie のトークンを付けて、API から読んで中継する。 */
export async function relayGet(path: ReadPath): Promise<NextResponse> {
  const token = (await cookies()).get(TOKEN_COOKIE)?.value;
  if (!token) return unauthorized();
  let response: Response;
  try {
    response = await fetch(apiUrl(path), {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
      redirect: "error",
      signal: AbortSignal.timeout(10_000),
    });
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

const BODY_LIMIT = 8 * 1024;

/**
 * JSON の本文を読む。JSON 以外（ほかのサイトのフォームからの送信など）と、大きすぎる本文は undefined。
 * ログインしていない人からも届くので、上限を超えた時点で読むのをやめる。
 */
export async function readJsonBody(request: Request): Promise<string | undefined> {
  if (!request.headers.get("content-type")?.startsWith("application/json")) return undefined;
  const reader = request.body?.getReader();
  const chunks: Uint8Array[] = [];
  let size = 0;
  while (reader) {
    const { done, value } = await reader.read();
    if (done) break;
    size += value.byteLength;
    if (size > BODY_LIMIT) return undefined;
    chunks.push(value);
  }
  return Buffer.concat(chunks).toString("utf8");
}

/** API の返事の、状態コードと本文だけを中継する。 */
export async function relay(response: Response): Promise<NextResponse> {
  return new NextResponse(await response.text(), {
    status: response.status,
    headers: { "Content-Type": "application/json" },
  });
}

function failure(status: number, code: ApiError["code"], message: string): NextResponse {
  return NextResponse.json({ code, message } satisfies ApiError, { status });
}

export const badRequest = () => failure(400, "invalid_request", "送った内容に誤りがあります。");
export const unauthorized = () => failure(401, "unauthorized", "ログインが必要です。");
export const unreachable = () => failure(502, "internal", "サーバーにつながりませんでした。少し待って、もう一度送ってください。");
