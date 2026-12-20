import { badRequest, relayDelete, relayGet } from "@/lib/backend";

// ブラウザから届いた値は、会話の番号の形のものだけを、API の経路に入れる
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export async function GET(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!UUID.test(id)) return badRequest();
  return relayGet(`/conversations/${id}`);
}

export async function DELETE(_request: Request, { params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!UUID.test(id)) return badRequest();
  return relayDelete(`/conversations/${id}`);
}
