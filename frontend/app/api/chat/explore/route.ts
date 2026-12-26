import { relayPostAsUser } from "@/lib/backend";

// Cookie のトークンを付けて、断った質問を調べる求めを API に中継する（docs/adr/0072-bigquery-fallback.md）
export async function POST(request: Request) {
  return relayPostAsUser("/chat/explore", request);
}
