import type { ReactNode } from "react";
import { ConversationsProvider } from "@/components/conversations";

// 質問の画面（/）とレポート（/reports）を包む。会話の履歴の一覧を、ここで 1 回だけ持つ（docs/adr/0045-app-frame.md）
// ログインの確かめは、ここではしない。レイアウトは、ページを移っても作り直されないので、各ページで確かめる
export default function AppLayout({ children }: { children: ReactNode }) {
  return <ConversationsProvider>{children}</ConversationsProvider>;
}
