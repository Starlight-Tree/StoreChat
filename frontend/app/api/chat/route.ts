import { relayPostAsUser } from "@/lib/backend";

export async function POST(request: Request) {
  return relayPostAsUser("/chat", request);
}
