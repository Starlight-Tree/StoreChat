import { relayGet } from "@/lib/backend";

// 過去の会話の一覧を API に中継する
export const GET = () => relayGet("/conversations");
