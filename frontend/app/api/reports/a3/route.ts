import { badRequest, readJsonBody, relayA3 } from "@/lib/backend";

// A3 のレポート（docs/adr/0059-a3-report.md）。会話の番号・答えの番号・対策の欄の文を、API に中継する。値の検査は、API がする。
// Accept が application/pdf なら PDF を、それ以外は紙の部品（JSON）を返す
export async function POST(request: Request) {
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();
  const pdf = (request.headers.get("accept") ?? "").includes("application/pdf");
  return relayA3(body, pdf);
}
