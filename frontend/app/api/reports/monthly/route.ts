import { relayGet } from "@/lib/backend";

// 最初の画面のまとめ（docs/adr/0068-home-briefing.md）が、最新の月の集計を読む。店長には担当の店舗だけ（API がしぼる）
export const GET = () => relayGet("/reports/monthly");
