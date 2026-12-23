import { relayPostAsUser } from "@/lib/backend";

// Cookie のトークンを付けて、ガイドで選んだ条件を API に中継する。値の検査は、API がする
export async function POST(request: Request) {
  return relayPostAsUser("/guide", request);
}
