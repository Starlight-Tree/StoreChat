import { relayPostAsUser } from "@/lib/backend";

// Cookie のトークンを付けて、質問を API に中継する
export async function POST(request: Request) {
  return relayPostAsUser("/chat", request);
}
