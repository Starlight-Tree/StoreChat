import { badRequest, readJsonBody, relayReview } from "@/lib/backend";

// ブラウザから届いた値は、番号の形のものだけを、API の経路に入れる
const ID = /^[1-9]\d{0,17}$/;

// 調べた質問の採用・使わない・戻す（docs/adr/0075-adopted-queries.md）
export async function PUT(request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const body = await readJsonBody(request);
  if (!ID.test(id) || body === undefined) return badRequest();
  return relayReview(id, body);
}
