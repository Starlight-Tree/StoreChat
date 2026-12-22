import { relayReorderPoints } from "@/lib/backend";

// 発注点（在庫のレポートの「発注点」のタブ）を API に中継する。?store_id= は、形が正しければ渡す
export const GET = (request: Request) => relayReorderPoints(new URL(request.url).searchParams.get("store_id"));
