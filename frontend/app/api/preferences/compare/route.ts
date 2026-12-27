import { badRequest, readJsonBody, relayDefaultComparison } from "@/lib/backend";

// 比べ方を選ぶ（docs/adr/0077-remembered-answers.md）。値の検査は、API がする
export async function PUT(request: Request) {
  const body = await readJsonBody(request);
  if (body === undefined) return badRequest();
  return relayDefaultComparison(body);
}
