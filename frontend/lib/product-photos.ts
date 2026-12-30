/** 写真のある商品の番号。写真は public/images/products/<番号>.jpg（180px 四方。AI で作った架空の商品。docs/adr/0091-past-order-points.md） */
const PRODUCTS_WITH_PHOTO = new Set([176]);

/** 商品の写真の URL。写真が無ければ undefined（枠も出さない） */
export function productPhoto(productId: number): string | undefined {
  return PRODUCTS_WITH_PHOTO.has(productId) ? `/images/products/${productId}.jpg` : undefined;
}
