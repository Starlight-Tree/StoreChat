import { relayDelete } from "@/lib/backend";

// 自分の覚えている答えを、全部消す（docs/adr/0077-remembered-answers.md）。Cookie のトークンを付けて API に中継する
export const DELETE = () => relayDelete("/me/preferences");
