/**
 * 商品の写真は public/images/products/<番号>.jpg（180px 四方。AI で作った架空の商品。docs/adr/0091-past-order-points.md）。
 * 「牛乳」「牛乳（お徳用）」のように、容量やサイズだけが違う商品は、同じ写真を使う。
 * [最初の番号, 最後の番号, 種類の数]。この範囲は、同じ種類が「種類の数」おきに並ぶ（番号は backend/internal/seed/catalog.go の並び順）
 */
const VARIANTS = [
  [1, 34, 17], // 飲料: 500ml・2L
  [35, 67, 11], // 乳製品: 通常・お徳用・プレミアム
  [101, 133, 11], // 惣菜: 通常・大盛り・ハーフ
  [134, 166, 11], // 菓子: 通常・大袋・期間限定
  [167, 200, 17], // 日用品: 通常・お徳用
] as const;
const LAST_PRODUCT = 206;

/** 商品の写真の URL。写真が無ければ undefined（枠も出さない） */
export function productPhoto(productId: number): string | undefined {
  if (productId < 1 || productId > LAST_PRODUCT) return undefined;
  const range = VARIANTS.find(([first, last]) => productId >= first && productId <= last);
  const photo = range ? range[0] + ((productId - range[0]) % range[2]) : productId;
  return `/images/products/${photo}.jpg`;
}
