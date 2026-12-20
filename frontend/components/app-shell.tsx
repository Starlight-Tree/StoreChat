"use client";

import type { ComponentProps, ReactNode } from "react";
import { useConversations } from "./conversations";
import { Sidebar } from "./sidebar";

type Props = Omit<ComponentProps<typeof Sidebar>, "conversations" | "onLogout" | "onDelete"> & {
  /** 会話を削除したあと（開いている会話なら、画面を空にする） */
  onDeleted?: (id: string) => void;
  /** 左の欄より前に置くもの（質問の画面の「質問の入力へ移動」） */
  lead?: ReactNode;
  children: ReactNode;
};

async function logout() {
  await fetch("/api/logout", { method: "POST" });
  window.location.replace("/login");
}

/** 質問の画面とレポートの共通の枠（ADR-0045）。左の欄と中身を横に並べる。左の欄に渡す状態は、各画面が決める。会話の一覧は、2 つの画面の上で持っているものを出す。 */
export function AppShell({ lead, children, onDeleted, ...sidebar }: Props) {
  const { conversations, remove } = useConversations();

  async function deleteConversation(id: string) {
    const removed = await remove(id);
    if (removed) onDeleted?.(id);
    return removed;
  }

  return (
    <div className="flex min-h-dvh">
      {lead}
      <Sidebar {...sidebar} conversations={conversations} onDelete={deleteConversation} onLogout={() => void logout()} />
      {children}
    </div>
  );
}
