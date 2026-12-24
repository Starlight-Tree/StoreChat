import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { StockItem } from "@/components/stock-item";
import { canRenameFrom, canSeeUsageFrom, displayNameFrom, EMAIL_COOKIE, TOKEN_COOKIE } from "@/lib/session";

// 在庫の推移のページ（docs/adr/0065-stock-trend.md）。URL は /reports/stock/<店舗>/<商品>。
// 数は、発注点のタブと同じく、ブラウザーが中継（/api/inventory/stock-trend）から読む
export default async function StockItemPage({ params }: { params: Promise<{ store: string; product: string }> }) {
  const store = await cookies();
  if (!store.has(TOKEN_COOKIE)) redirect("/login");
  const { store: storeId, product: productId } = await params;
  const account = { email: store.get(EMAIL_COOKIE)?.value, displayName: displayNameFrom(store), canRename: canRenameFrom(store), canSeeUsage: canSeeUsageFrom(store) };
  return <StockItem {...account} storeId={storeId} productId={productId} />;
}
