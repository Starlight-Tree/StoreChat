// 画面のサーバーから API を呼ぶ。中継する先は、環境変数 API_URL と、下の経路だけ。
// ブラウザから届いた URL へは送らない（docs/adr/0002-architecture.md）。
import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import type { Error as ApiError } from "@/lib/api";
import { SESSION_COOKIES, TOKEN_COOKIE } from "@/lib/session";

type Path = "/login" | "/chat" | "/guide" | "/me/display-name" | "/me/home-metrics" | "/reports/a3";
type ReadPath = "/conversations" | `/conversations/${string}` | "/catalog" | "/usage/daily" | "/inventory/outlook" | "/inventory/reorder-points" | "/inventory/stock-trend" | "/reports/monthly" | "/me/home-metrics";
type ReportPath = "/reports/monthly" | "/reports/monthly/excel";

const apiUrl = (path: Path | ReadPath | ReportPath) => new URL(path, process.env.API_URL ?? "http://localhost:8080");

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
export function relayGet(path: ReadPath): Promise<NextResponse> {
  return relayAsUser(path, "GET");
}

/** Cookie のトークンを付けて、過去の会話の削除を中継する。 */
export function relayDelete(path: `/conversations/${string}`): Promise<NextResponse> {
  return relayAsUser(path, "DELETE");
}

/** Cookie のトークンを付けて、JSON の本文を API に POST で中継する（質問・ガイド）。値の検査は、API がする。 */
export async function relayPostAsUser(path: "/chat" | "/guide", request: Request): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();

  let response: Response;
  try {
    response = await postToApi(path, body, token);
  } catch {
    return unreachable();
  }
  return relayDroppingExpired(response);
}

async function relayAsUser(path: ReadPath, method: "GET" | "DELETE", query?: URLSearchParams): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  let response: Response;
  try {
    const url = apiUrl(path);
    if (query) url.search = query.toString();
    response = await callApi(url, token, { method, timeout: 10_000 });
  } catch {
    return unreachable();
  }
  return relayDroppingExpired(response);
}

/** 店舗の番号は、形が正しいものだけを API に渡す。 */
function storeQuery(storeId: string | null): URLSearchParams | undefined {
  return storeId && /^\d{1,6}$/.test(storeId) ? new URLSearchParams({ store_id: storeId }) : undefined;
}

/**
 * Cookie のトークンを付けて、欠品の見込みを API から読んで中継する（docs/adr/0052-stock-outlook.md）。
 * 店舗の番号は、形が正しいものだけを API に渡す。
 */
export function relayOutlook(storeId: string | null): Promise<NextResponse> {
  return relayAsUser("/inventory/outlook", "GET", storeQuery(storeId));
}

/**
 * Cookie のトークンを付けて、発注点を API から読んで中継する（docs/adr/0053-reorder-point.md）。
 * 店舗の番号は、形が正しいものだけを API に渡す。
 */
export function relayReorderPoints(storeId: string | null): Promise<NextResponse> {
  return relayAsUser("/inventory/reorder-points", "GET", storeQuery(storeId));
}

/**
 * Cookie のトークンを付けて、店舗 × 商品の在庫の推移を API から読んで中継する（docs/adr/0065-stock-trend.md）。
 * 番号は、形が正しいときだけ API に渡す。誤りは、API を呼ばずに 400。
 */
export async function relayStockTrend(storeId: string | null, productId: string | null): Promise<NextResponse> {
  const id = /^\d{1,6}$/;
  if (!storeId || !productId || !id.test(storeId) || !id.test(productId)) return badRequest();
  return relayAsUser("/inventory/stock-trend", "GET", new URLSearchParams({ store_id: storeId, product_id: productId }));
}

/** Cookie のトークンを付けて、自分の表示名の変更（本文は {"display_name": …}）を API に中継する（docs/adr/0049-display-name.md）。 */
export function relayDisplayName(body: string): Promise<NextResponse> {
  return relayPutAsUser("/me/display-name", body);
}

/** Cookie のトークンを付けて、自分の追っている指標の変更（本文は {"metrics": […]}）を API に中継する（docs/adr/0068-home-briefing.md）。値の検査は、API がする。 */
export function relayHomeMetrics(body: string): Promise<NextResponse> {
  return relayPutAsUser("/me/home-metrics", body);
}

async function relayPutAsUser(path: "/me/display-name" | "/me/home-metrics", body: string): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  let response: Response;
  try {
    response = await callApi(apiUrl(path), token, { method: "PUT", contentType: "application/json", body, timeout: 10_000 });
  } catch {
    return unreachable();
  }
  return relayDroppingExpired(response);
}

/** 集計のページの指定。形が正しいものだけを API に渡す（月 "2026-11"、店舗の番号）。 */
export type ReportQuery = { month?: string; store_id?: string };

function reportUrl(path: ReportPath, query: ReportQuery): URL {
  const url = apiUrl(path);
  if (query.month && /^\d{4}-\d{2}$/.test(query.month)) url.searchParams.set("month", query.month);
  if (query.store_id && /^\d{1,6}$/.test(query.store_id)) url.searchParams.set("store_id", query.store_id);
  return url;
}

/**
 * Cookie のトークンを付けて、集計のページの数を API から読む。トークンが無いときは undefined。
 * 画面のサーバーが読むので、期限切れ（401）の扱いは、呼ぶ側で決める。
 */
export function readReport(query: ReportQuery): Promise<Response | undefined> {
  return readAsUser(() => reportUrl("/reports/monthly", query));
}

/**
 * Cookie のトークンを付けて、利用の合計を API から読む（本部だけ。docs/adr/0051-role-pages.md）。トークンが無いときは undefined。
 * 画面のサーバーが読むので、期限切れ（401）と店長の断り（403）の扱いは、呼ぶ側で決める。
 */
export function readUsage(): Promise<Response | undefined> {
  return readAsUser(() => apiUrl("/usage/daily"));
}

/** Cookie のトークンを付けて、画面のサーバーが API から読む。トークンが無いときは undefined、つながらないときは 502 の返事。 */
async function readAsUser(url: () => URL): Promise<Response | undefined> {
  const token = await sessionToken();
  if (!token) return undefined;
  try {
    return await callApi(url(), token, { timeout: 10_000 });
  } catch {
    return new Response(null, { status: 502 });
  }
}

/** 集計のページと同じ数の Excel を、API から受け取って、そのまま返す。失敗は、API のエラー（JSON）を中継する。 */
export async function relayExcel(query: ReportQuery): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  let response: Response;
  try {
    response = await callApi(reportUrl("/reports/monthly/excel", query), token, { timeout: 30_000 });
  } catch {
    return unreachable();
  }
  // ここは、401 でも Cookie を捨てない（今の動きのまま）
  if (!response.ok) return relay(response);
  return download(response);
}

/**
 * Cookie のトークンを付けて、A3 のレポートの求めを API に中継する（docs/adr/0059-a3-report.md）。
 * pdf なら PDF をそのまま返し（保存のファイル名と no-store も）、それ以外は紙の部品（JSON）。失敗は、API のエラー（JSON）を中継する。
 */
export async function relayA3(body: string, pdf: boolean): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  let response: Response;
  try {
    response = await callApi(apiUrl("/reports/a3"), token, {
      method: "POST",
      contentType: "application/json",
      accept: pdf ? "application/pdf" : "application/json",
      body,
      timeout: 30_000,
    });
  } catch {
    return unreachable();
  }
  if (!response.ok || !pdf) return relayDroppingExpired(response);
  return download(response, { "X-Content-Type-Options": "nosniff" });
}

/** Cookie に入れたトークン。無ければ undefined。 */
async function sessionToken(): Promise<string | undefined> {
  return (await cookies()).get(TOKEN_COOKIE)?.value;
}

type ApiCall = { method?: "GET" | "POST" | "PUT" | "DELETE"; contentType?: string; accept?: string; body?: string; timeout: number };

/** トークンを付けて API を呼ぶ。つながらないときは投げる（呼ぶ側で、502 の返事にする）。 */
function callApi(url: URL, token: string, call: ApiCall): Promise<Response> {
  const headers: Record<string, string> = {};
  if (call.contentType) headers["Content-Type"] = call.contentType;
  if (call.accept) headers.Accept = call.accept;
  headers.Authorization = `Bearer ${token}`;
  return fetch(url, {
    method: call.method,
    headers,
    body: call.body,
    cache: "no-store",
    redirect: "error",
    signal: AbortSignal.timeout(call.timeout),
  });
}

/** API の返事を中継する。期限切れなどで使えないトークン（401）は、Cookie から捨てる。 */
async function relayDroppingExpired(response: Response): Promise<NextResponse> {
  const result = await relay(response);
  if (response.status === 401) {
    for (const name of SESSION_COOKIES) result.cookies.delete(name);
  }
  return result;
}

/** ファイル（Excel・PDF）を、保存に要るヘッダーだけ写して返す。 */
function download(response: Response, extra: Record<string, string> = {}): NextResponse {
  const headers = new Headers({ "Cache-Control": "no-store", ...extra });
  for (const name of ["Content-Type", "Content-Disposition", "Content-Length"]) {
    const value = response.headers.get(name);
    if (value) headers.set(name, value);
  }
  return new NextResponse(response.body, { status: 200, headers });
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
  // 204 は、本文を付けられない
  if (response.status === 204) return new NextResponse(null, { status: 204 });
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
