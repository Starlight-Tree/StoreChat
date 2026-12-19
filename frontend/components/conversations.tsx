"use client";

import { useCallback, useEffect, useState } from "react";
import type { ConversationList, ConversationSummary } from "@/lib/api";

/**
 * 過去の会話の一覧。開いたときに読み、reload で読み直す。
 * 読めるまでは undefined（「ここに並びます」の案内を、読む前に出さないように）。
 * 読めなくても、質問はできる。期限切れは、質問を送ったときにログイン画面へ戻す。
 */
export function useConversations() {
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
  return { conversations, reload };
}
