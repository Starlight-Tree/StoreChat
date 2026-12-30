// 画面のサーバーから API を呼ぶ。中継する先は、環境変数 API_URL と、下の経路だけ。
// ブラウザから届いた URL へは送らない（docs/adr/0002-architecture.md）。
import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import type { Error as ApiError } from "@/lib/api";
import { SESSION_COOKIES, TOKEN_COOKIE } from "@/lib/session";

type WritePath = "/chat" | "/chat/explore" | "/guide" | "/me/display-name" | "/me/home-metrics" | "/me/preferences/compare" | "/reports/a3";
type ReadPath = "/conversations" | `/conversations/${string}` | "/catalog" | "/usage/daily" | "/explorations" | "/inventory/event-deadlines" | "/inventory/outlook" | "/inventory/reorder-points" | "/inventory/stock-trend" | "/inventory/store-trends" | "/reports/monthly" | "/me/home-metrics" | "/me/preferences" | `/me/preferences/${string}`;
type ReviewPath = `/explorations/${string}/review`;
type ReportPath = "/reports/monthly" | "/reports/monthly/excel";

const apiUrl = (path: "/login" | WritePath | ReadPath | ReviewPath | ReportPath) => new URL(path, process.env.API_URL ?? "http://localhost:8080");

/** API の待ち時間（ミリ秒）。AI を呼ぶことがある POST・ふつうの読み書き・ファイル（Excel・PDF） */
const POST_TIMEOUT = 55_000;
const TIMEOUT = 10_000;
const FILE_TIMEOUT = 30_000;

/** ログインの求めを API に送る（まだトークンがない）。つながらないときは投げる。 */
export function postToApi(path: "/login", body: string): Promise<Response> {
  return callApi(apiUrl(path), undefined, { method: "POST", contentType: "application/json", body, timeout: POST_TIMEOUT });
}

/** Cookie のトークンを付けて、API から読んで中継する。 */
export function relayGet(path: ReadPath): Promise<NextResponse> {
  return relayRead(path);
}

/** Cookie のトークンを付けて、過去の会話と、覚えている設定（docs/adr/0077-remembered-answers.md）の削除を中継する。 */
export function relayDelete(path: `/conversations/${string}` | "/me/preferences" | `/me/preferences/${string}`): Promise<NextResponse> {
  return callAsUser(() => apiUrl(path), { method: "DELETE", timeout: TIMEOUT });
}

/** Cookie のトークンを付けて、JSON の本文を API に POST で中継する（質問・ガイド）。値の検査は、API がする。 */
export async function relayPostAsUser(path: "/chat" | "/chat/explore" | "/guide", request: Request): Promise<NextResponse> {
  // 401 を 400 より先に返すので、本文を読む前に見る
  if (!(await sessionToken())) return unauthorized();
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();
  return callAsUser(() => apiUrl(path), { method: "POST", contentType: "application/json", body, timeout: POST_TIMEOUT });
}

function relayRead(path: ReadPath, query?: URLSearchParams): Promise<NextResponse> {
  const target = () => {
    const url = apiUrl(path);
    if (query) url.search = query.toString();
    return url;
  };
  return callAsUser(target, { method: "GET", timeout: TIMEOUT });
}

/** 店舗・商品の番号の形 */
const ID = /^\d{1,6}$/;

/** 店舗の番号は、形が正しいものだけを API に渡す。 */
function storeQuery(storeId: string | null): URLSearchParams | undefined {
  return storeId && ID.test(storeId) ? new URLSearchParams({ store_id: storeId }) : undefined;
}

/**
 * Cookie のトークンを付けて、欠品の見込みを API から読んで中継する（docs/adr/0052-stock-outlook.md）。
 * 店舗の番号は、形が正しいものだけを API に渡す。
 */
export function relayOutlook(storeId: string | null): Promise<NextResponse> {
  return relayRead("/inventory/outlook", storeQuery(storeId));
}

/**
 * Cookie のトークンを付けて、発注点を API から読んで中継する（docs/adr/0053-reorder-point.md）。
 * 店舗の番号は、形が正しいものだけを API に渡す。
 */
export function relayReorderPoints(storeId: string | null): Promise<NextResponse> {
  return relayRead("/inventory/reorder-points", storeQuery(storeId));
}

/**
 * Cookie のトークンを付けて、行事の発注の期限を API から読んで中継する（docs/adr/0079-event-order-deadline.md）。
 * 店舗の番号は、形が正しいものだけを API に渡す。
 */
export function relayEventDeadlines(storeId: string | null): Promise<NextResponse> {
  return relayRead("/inventory/event-deadlines", storeQuery(storeId));
}

/**
 * Cookie のトークンを付けて、店舗 × 商品の在庫の推移を API から読んで中継する（docs/adr/0065-stock-trend.md）。
 * 番号は、形が正しいときだけ API に渡す。誤りは、API を呼ばずに 400。
 */
export async function relayStockTrend(storeId: string | null, productId: string | null): Promise<NextResponse> {
  if (!storeId || !productId || !ID.test(storeId) || !ID.test(productId)) return badRequest();
  return relayRead("/inventory/stock-trend", new URLSearchParams({ store_id: storeId, product_id: productId }));
}

/**
 * Cookie のトークンを付けて、1 つの商品の、店舗ごとの在庫の推移を API から読んで中継する（docs/adr/0092-stock-trend-stores.md）。
 * 番号は、形が正しいときだけ API に渡す。誤りは、API を呼ばずに 400。
 */
export async function relayStoreTrends(productId: string | null): Promise<NextResponse> {
  if (!productId || !ID.test(productId)) return badRequest();
  return relayRead("/inventory/store-trends", new URLSearchParams({ product_id: productId }));
}

/** Cookie のトークンを付けて、自分の表示名の変更（本文は {"display_name": …}）を API に中継する（docs/adr/0049-display-name.md）。 */
export function relayDisplayName(body: string): Promise<NextResponse> {
  return relayPutAsUser("/me/display-name", body);
}

/** Cookie のトークンを付けて、自分の追っている指標の変更（本文は {"metrics": […]}）を API に中継する（docs/adr/0068-home-briefing.md）。値の検査は、API がする。 */
export function relayHomeMetrics(body: string): Promise<NextResponse> {
  return relayPutAsUser("/me/home-metrics", body);
}

/** Cookie のトークンを付けて、調べた質問の採用・使わない・戻す（本文は {"review": …}）を API に中継する（docs/adr/0075-adopted-queries.md）。値の検査は、API がする。 */
export function relayReview(id: string, body: string): Promise<NextResponse> {
  return relayPutAsUser(`/explorations/${id}/review`, body);
}

/** Cookie のトークンを付けて、自分の比べ方の変更（本文は {"compare": …}）を API に中継する（docs/adr/0077-remembered-answers.md）。値の検査は、API がする。 */
export function relayDefaultComparison(body: string): Promise<NextResponse> {
  return relayPutAsUser("/me/preferences/compare", body);
}

function relayPutAsUser(path: "/me/display-name" | "/me/home-metrics" | "/me/preferences/compare" | ReviewPath, body: string): Promise<NextResponse> {
  return callAsUser(() => apiUrl(path), { method: "PUT", contentType: "application/json", body, timeout: TIMEOUT });
}

/** 集計のページの指定。形が正しいものだけを API に渡す（月 "2026-11"、店舗の番号）。 */
export type ReportQuery = { month?: string; store_id?: string };

function reportUrl(path: ReportPath, query: ReportQuery): URL {
  const url = apiUrl(path);
  if (query.month && /^\d{4}-\d{2}$/.test(query.month)) url.searchParams.set("month", query.month);
  if (query.store_id && ID.test(query.store_id)) url.searchParams.set("store_id", query.store_id);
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

/**
 * Cookie のトークンを付けて、調べた質問の一覧を API から読む（採用できる人だけ。docs/adr/0075-adopted-queries.md）。トークンが無いときは undefined。
 * 期限切れ（401）と、ほかの人の断り（403）の扱いは、呼ぶ側で決める。
 */
export function readExplorations(): Promise<Response | undefined> {
  return readAsUser(() => apiUrl("/explorations"));
}

/**
 * Cookie のトークンを付けて、自分の覚えている設定を API から読む（docs/adr/0077-remembered-answers.md）。トークンが無いときは undefined。
 * 期限切れ（401）の扱いは、呼ぶ側で決める。
 */
export function readPreferences(): Promise<Response | undefined> {
  return readAsUser(() => apiUrl("/me/preferences"));
}

/** Cookie のトークンを付けて、自分の追っている指標を API から読む（docs/adr/0068-home-briefing.md）。トークンが無いときは undefined。 */
export function readHomeMetrics(): Promise<Response | undefined> {
  return readAsUser(() => apiUrl("/me/home-metrics"));
}

/** Cookie のトークンを付けて、画面のサーバーが API から読む。トークンが無いときは undefined、つながらないときは 502 の返事。 */
async function readAsUser(url: () => URL): Promise<Response | undefined> {
  const token = await sessionToken();
  if (!token) return undefined;
  try {
    return await callApi(url(), token, { timeout: TIMEOUT });
  } catch {
    return new Response(null, { status: 502 });
  }
}

/** 集計のページと同じ数の Excel を、API から受け取って、そのまま返す。失敗は、API のエラー（JSON）を中継する。 */
export function relayExcel(query: ReportQuery): Promise<NextResponse> {
  // ここは、401 でも Cookie を捨てない（今の動きのまま）
  return callAsUser(() => reportUrl("/reports/monthly/excel", query), { timeout: FILE_TIMEOUT }, (response) => (response.ok ? download(response) : relay(response)));
}

/**
 * Cookie のトークンを付けて、A3 のレポートの求めを API に中継する（docs/adr/0059-a3-report.md）。
 * pdf なら PDF をそのまま返し（保存のファイル名と no-store も）、それ以外は紙の部品（JSON）。失敗は、API のエラー（JSON）を中継する。
 */
export function relayA3(body: string, pdf: boolean): Promise<NextResponse> {
  return callAsUser(
    () => apiUrl("/reports/a3"),
    { method: "POST", contentType: "application/json", accept: pdf ? "application/pdf" : "application/json", body, timeout: FILE_TIMEOUT },
    (response) => (response.ok && pdf ? download(response, { "X-Content-Type-Options": "nosniff" }) : relayDroppingExpired(response)),
  );
}

/**
 * Cookie のトークンを付けて API を呼び、返事を done で中継する。トークンが無いときは 401、つながらないときは 502。
 * url は関数で受ける（組み立ての失敗も 502 にする）。
 */
async function callAsUser(
  url: () => URL,
  call: ApiCall,
  done: (response: Response) => NextResponse | Promise<NextResponse> = relayDroppingExpired,
): Promise<NextResponse> {
  const token = await sessionToken();
  if (!token) return unauthorized();
  let response: Response;
  try {
    response = await callApi(url(), token, call);
  } catch {
    return unreachable();
  }
  return done(response);
}

/** Cookie に入れたトークン。無ければ undefined。 */
async function sessionToken(): Promise<string | undefined> {
  return (await cookies()).get(TOKEN_COOKIE)?.value;
}

type ApiCall = { method?: "GET" | "POST" | "PUT" | "DELETE"; contentType?: string; accept?: string; body?: string; timeout: number };

/** API を呼ぶ。トークンがあれば付ける。つながらないときは投げる（呼ぶ側で、502 の返事にする）。 */
function callApi(url: URL, token: string | undefined, call: ApiCall): Promise<Response> {
  const headers: Record<string, string> = {};
  if (call.contentType) headers["Content-Type"] = call.contentType;
  if (call.accept) headers.Accept = call.accept;
  if (token) headers.Authorization = `Bearer ${token}`;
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
