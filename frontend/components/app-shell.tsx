"use client";

import { useRouter } from "next/navigation";
import { useState, type ComponentProps, type ReactNode } from "react";
import { conversationPath } from "@/lib/conversation-url";
import { useConversations } from "./conversations";
import { PageBar } from "./page-bar";
import { SampleNote } from "./sample-note";
import { Sidebar } from "./sidebar";

type ShellProps = Omit<ComponentProps<typeof Sidebar>, "conversations" | "onLogout" | "onDelete"> & {
  /** 会話を削除したあと（開いている会話なら、画面を空にする） */
  onDeleted?: (id: string) => void;
  /** 左の欄より前に置くもの（質問の画面の「質問の入力へ移動」） */
  lead?: ReactNode;
  children: ReactNode;
};

/** 質問の画面とほかのページの共通の枠（ADR-0045）。左の欄と中身を横に並べる。左の欄に渡す状態は、各画面が決める。会話の一覧は、ConversationsProvider が持っているものを出す。 */
export function AppShell({ lead, children, onDeleted, ...sidebar }: ShellProps) {
  const { conversations, remove } = useConversations();
  const [logoutError, setLogoutError] = useState<string>();

  // Cookie は画面から消せない（HttpOnly）ので、サーバーに届かなければ、ログアウトできていない
  async function logout() {
    setLogoutError(undefined);
    try {
      const response = await fetch("/api/logout", { method: "POST" });
      if (!response.ok) throw new Error();
      window.location.replace("/login");
    } catch {
      setLogoutError("ログアウトできませんでした。通信を確かめて、もう一度お試しください。");
    }
  }

  async function deleteConversation(id: string) {
    const removed = await remove(id);
    if (removed) onDeleted?.(id);
    return removed;
  }

  return (
    <div className="flex min-h-dvh">
      {lead}
      <Sidebar {...sidebar} error={logoutError ?? sidebar.error} conversations={conversations} onDelete={deleteConversation} onLogout={() => void logout()} />
      {children}
    </div>
  );
}

type PageProps = Omit<ShellProps, "lead" | "onDeleted" | "ready" | "busy" | "onNew" | "onOpen"> & {
  /** 中身を読み直しているか（aria-busy）。読み直しのないページは、省く */
  pending?: boolean;
  /** 上の帯の「← ホーム」に続けて置くもの（docs/adr/0093-home-link.md）。null なら「← ホーム」だけ。省くと、帯を出さない */
  bar?: ReactNode;
  /** 注記（架空のサンプル）を出すか */
  sampleNote?: boolean;
  /** 中身の幅を、会話のページと同じ 1280px までにするか（大きなグラフのページ） */
  wide?: boolean;
};

/** 質問の画面の外のページ（レポート・在庫の推移・利用状況・調べた質問・覚えている設定）の枠。新しいセッションと過去の会話は、質問の画面へ移って開く。 */
export function PageShell({ pending, bar, sampleNote, wide, children, ...sidebar }: PageProps) {
  const router = useRouter();
  return (
    <AppShell {...sidebar} ready busy={false} onNew={() => router.push("/")} onOpen={(id) => router.push(conversationPath(id))}>
      <main className="flex min-w-0 flex-1 flex-col px-8 pt-6 max-md:px-4" aria-busy={pending}>
        {bar !== undefined && <PageBar>{bar}</PageBar>}
        <div className={`mx-auto w-full flex-1 pb-4 ${wide ? "max-w-[1280px]" : "max-w-[66rem]"}`}>{children}</div>
        {/* 注記は、質問の画面と同じく、画面のいちばん下にいつも出す（中身が長いときは、その上を流れる） */}
        {sampleNote && <SampleNote className="sticky bottom-0 z-10 -mx-8 mt-auto bg-background pt-1.5 pb-2.5 shadow-[0_1px_0_var(--background)] max-md:-mx-4" />}
      </main>
    </AppShell>
  );
}
