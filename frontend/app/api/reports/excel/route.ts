import { relayExcel } from "@/lib/backend";

// 集計のページと同じ数の Excel（xlsx）を API から受け取って、保存できる形で返す。月と店舗は、URL の指定のとおり
export const GET = (request: Request) => {
  const { searchParams } = new URL(request.url);
  return relayExcel({ month: searchParams.get("month") ?? undefined, store_id: searchParams.get("store_id") ?? undefined });
};
