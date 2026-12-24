import { badRequest, readJsonBody, relayGet, relayHomeMetrics } from "@/lib/backend";

// 自分の追っている指標（docs/adr/0068-home-briefing.md）。Cookie のトークンを付けて API に中継する（値の検査は API がする）
export const GET = () => relayGet("/me/home-metrics");

export async function PUT(request: Request) {
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();
  return relayHomeMetrics(body);
}
