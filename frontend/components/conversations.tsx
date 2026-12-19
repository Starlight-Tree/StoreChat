"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { ConversationList, ConversationSummary } from "@/lib/api";

type Value = {
  /** 読めるまでは undefined（「ここに並びます」の案内を、読む前に出さないように） */
  conversations?: ConversationSummary[];
  /** 読み直す。質問に答えが返ったときに呼ぶ */
  reload: () => Promise<void>;
};

const Context = createContext<Value | null>(null);

/**
 * 過去の会話の一覧を、質問の画面とレポートの上（app/(app)/layout.tsx）で 1 回だけ持つ（docs/adr/0045-app-frame.md）。
 * 読むのは、開いたときと、reload のとき。画面を移っても、読み直さない。
 * 読めなくても、質問はできる。期限切れは、質問を送ったときにログイン画面へ戻す。
 */
export function ConversationsProvider({ children }: { children: ReactNode }) {
  const [conversations, setConversations] = useState<ConversationSummary[]>();
  const reload = useCallback(async () => {
    try {
      const response = await fetch("/api/conversations");
      if (response.ok) setConversations(((await response.json()) as ConversationList).conversations);
    } catch {}
  }, []);
  useEffect(() => {
    void reload();
  }, [reload]);
  const value = useMemo(() => ({ conversations, reload }), [conversations, reload]);
  return <Context value={value}>{children}</Context>;
}

/** 過去の会話の一覧と、読み直す関数。ConversationsProvider の中で使う */
export function useConversations(): Value {
  const value = useContext(Context);
  if (!value) throw new Error("useConversations は、ConversationsProvider の中で使う");
  return value;
}
