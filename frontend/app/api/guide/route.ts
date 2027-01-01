import { relayPostAsUser } from "@/lib/backend";

// 値の検査は、API がする
export async function POST(request: Request) {
  return relayPostAsUser("/guide", request);
}
