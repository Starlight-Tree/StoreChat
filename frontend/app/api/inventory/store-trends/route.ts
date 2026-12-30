import { relayStoreTrends } from "@/lib/backend";

// 1 つの商品の、店舗ごとの在庫の推移（在庫の推移のページの「店舗別」）を API に中継する。?product_id= は、形が正しいときだけ渡す（誤りは 400）
export const GET = (request: Request) => relayStoreTrends(new URL(request.url).searchParams.get("product_id"));
