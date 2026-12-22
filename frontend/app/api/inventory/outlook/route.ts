import { relayOutlook } from "@/lib/backend";

// 欠品の見込み（在庫のレポートの「欠品の見込み」のタブ）を API に中継する。?store_id= は、形が正しければ渡す
export const GET = (request: Request) => relayOutlook(new URL(request.url).searchParams.get("store_id"));
