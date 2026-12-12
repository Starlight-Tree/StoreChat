import { relayGet } from "@/lib/backend";

// ガイドの選択肢（データのある期間・店舗・カテゴリ・商品）を API に中継する
export const GET = () => relayGet("/catalog");
