import { badRequest, readJsonBody, relayDisplayName } from "@/lib/backend";
import { NAME_COOKIE, SESSION_HOURS, sessionCookieOptions } from "@/lib/session";

// 自分の表示名を変える。Cookie のトークンを付けて API に中継し、変わったら、名前の Cookie も入れ替える
// （値の検査は API がする。docs/adr/0049-display-name.md）
export async function PUT(request: Request) {
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();
  let name: unknown;
  try {
    name = (JSON.parse(body) as { display_name?: unknown }).display_name;
  } catch {
    return badRequest();
  }
  if (typeof name !== "string") return badRequest();

  const result = await relayDisplayName(JSON.stringify({ display_name: name }));
  if (result.status === 204) {
    // 期限は、トークンより後になっても構わない（トークンが切れたら、ログインし直して、Cookie も入れ替わる）
    const expires = new Date(Date.now() + SESSION_HOURS * 60 * 60 * 1000);
    result.cookies.set(NAME_COOKIE, encodeURIComponent(name.trim()), sessionCookieOptions(expires));
  }
  return result;
}
