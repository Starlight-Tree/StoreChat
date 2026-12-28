import { relayEventDeadlines } from "@/lib/backend";

// 行事の発注の期限（在庫のレポートの「行事」のタブと、最初の画面の要対応）を API に中継する。?store_id= は、形が正しければ渡す
export const GET = (request: Request) => relayEventDeadlines(new URL(request.url).searchParams.get("store_id"));
