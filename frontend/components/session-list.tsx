"use client";

import { useState } from "react";
import type { ConversationSummary } from "@/lib/api";
import { askedAt } from "@/lib/format";
import { ChevronDownIcon } from "./icons";
import { SessionMenu } from "./session-menu";
import { Button } from "./ui/button";

/** 左の欄の「セッション」（過去の会話の一覧）。見出しで畳める。sessionsOpen と onToggle は、左の欄が持つ（開閉を覚えておくため）。 */
export function SessionList({
  conversations,
  current,
  ready,
  busy,
  sessionsOpen,
  onToggle,
  onOpen,
  onDelete,
}: {
  conversations?: ConversationSummary[];
  current?: string;
  ready: boolean;
  busy: boolean;
  sessionsOpen: boolean;
  onToggle: () => void;
  onOpen: (id: string) => void;
  onDelete: (id: string) => Promise<boolean>;
}) {
  const [sessionsScrolled, setSessionsScrolled] = useState(false);
  return (
    <nav className="mt-[13px] mb-2 flex min-h-0 flex-[1_1_0] flex-col pt-2.5 rail:hidden" aria-label="過去の会話">
      <h2 className="pb-1">
        <Button
          variant="ghost"
          size="none"
          type="button"
          className="flex h-7 w-full items-center justify-start gap-1 rounded-md px-[0.6rem] py-0 text-[0.8rem] font-normal text-muted-foreground focus-visible:bg-muted focus-visible:outline-none"
          aria-expanded={sessionsOpen}
          aria-controls="session-list"
          onClick={onToggle}
        >
          セッション
          <span className="flex sessions-closed:-rotate-90">
            <ChevronDownIcon />
          </span>
        </Button>
      </h2>
      {conversations?.length === 0 && <p className="px-[0.6rem] text-[12.5px] leading-[1.6] text-muted-foreground sessions-closed:hidden">会話をすると、ここに並びます。</p>}
      {/* スクロールバーは出さない（Perplexity の左の欄と同じ）。続きがあることは端を薄くして示す。上端は、送ったときだけ（半分隠れた行が、空行に見えないように） */}
      <ul
        id="session-list"
        data-scrolled={sessionsScrolled || undefined}
        onScroll={(event) => setSessionsScrolled(event.currentTarget.scrollTop > 0)}
        className="flex min-h-0 flex-[1_1_0] sessions-closed:hidden scroll-pb-6 flex-col gap-[0.15rem] overflow-y-auto p-0.5 pb-6 [mask-image:linear-gradient(to_bottom,black_calc(100%-1.5rem),transparent)] [scrollbar-width:none] data-scrolled:[mask-image:linear-gradient(to_bottom,transparent,black_1.5rem,black_calc(100%-1.5rem),transparent)]"
      >
        {conversations?.map((item) => (
          <li key={item.conversation_id} className="group relative">
            <Button
              variant="ghost"
              size="none"
              type="button"
              className="history-item flex w-full min-w-0 flex-col rounded-md px-[0.6rem] py-[0.4rem] text-left text-body group-focus-within:pr-8 group-hover:pr-8 enabled:hover:bg-muted disabled:opacity-60 aria-[current=true]:text-foreground aria-[current=true]:shadow-[0_0_0_1px_var(--border)]"
              title={`${item.title}\n${askedAt(item.last_asked_at)}`}
              aria-current={item.conversation_id === current}
              disabled={!ready || busy}
              onClick={() => onOpen(item.conversation_id)}
            >
              <span className="line-clamp-1 text-[14px] leading-[1.4] wrap-anywhere">{item.title}</span>
            </Button>
            <SessionMenu title={item.title} disabled={!ready || busy} onDelete={() => onDelete(item.conversation_id)} />
          </li>
        ))}
      </ul>
    </nav>
  );
}
