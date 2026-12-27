import { badRequest, relayDelete } from "@/lib/backend";

// ブラウザから届いた値は、番号の形のものだけを、API の経路に入れる
const ID = /^[1-9]\d{0,17}$/;

// 自分の覚えている設定を、1 つ消す（docs/adr/0077-remembered-answers.md）
export async function DELETE(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!ID.test(id)) return badRequest();
  return relayDelete(`/me/preferences/${id}`);
}
