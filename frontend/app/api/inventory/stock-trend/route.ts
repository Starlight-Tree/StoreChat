import { relayStockTrend } from "@/lib/backend";

// 在庫の推移（在庫の推移のページ）を API に中継する。?store_id=&product_id= は、形が正しいときだけ渡す（誤りは 400）
export const GET = (request: Request) => {
  const params = new URL(request.url).searchParams;
  return relayStockTrend(params.get("store_id"), params.get("product_id"));
};
