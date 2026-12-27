"use client";

import { useEffect, useRef, useState } from "react";
import type { AnswerPreference } from "@/lib/api";
import { Button } from "./ui/button";

/** 設定を消す。もう無いもの（404）は、消えているのと同じ。消せなければ false */
export async function forget(id: number): Promise<boolean> {
  try {
    const response = await fetch(`/api/preferences/${id}`, { method: "DELETE" });
    if (response.status === 401) window.location.replace("/login");
    return response.ok || response.status === 404;
  } catch {
    return false;
  }
}

/** 設定を消したあとの文 */
export const FORGOTTEN = "消しました。次は、また聞き返します。";

const LABEL: Record<AnswerPreference["status"], string> = { remembered: "覚えました", used: "覚えている設定" };

/**
 * この答えで覚えた設定と、使った設定の行（docs/adr/0077-remembered-answers.md）。1 つにつき 1 行。
 * forgotten は、この画面で消した設定の番号。onForgotten がなければ（過去の会話）、「消す」を出さない。
 */
export function PreferenceNotes({ items, forgotten, onForgotten }: { items: AnswerPreference[]; forgotten: ReadonlySet<number>; onForgotten?: (id: number) => void }) {
  return items.map((item) => <Note key={item.preference_id} item={item} forgotten={forgotten.has(item.preference_id)} onForgotten={onForgotten} />);
}

function Note({ item, forgotten, onForgotten }: { item: AnswerPreference; forgotten: boolean; onForgotten?: (id: number) => void }) {
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  // 押したボタンは消えるので、替わりの文へ移る（ほかの答えの同じ行では、移らない）
  const pressed = useRef(false);
  const result = useRef<HTMLParagraphElement>(null);
  useEffect(() => {
    if (forgotten && pressed.current) result.current?.focus({ preventScroll: true });
  }, [forgotten]);

  async function erase() {
    setBusy(true);
    setFailed(false);
    const done = await forget(item.preference_id);
    setBusy(false);
    pressed.current = done;
    if (done) onForgotten?.(item.preference_id);
    else setFailed(true);
  }

  if (forgotten) {
    return (
      <p ref={result} tabIndex={-1} role="status" className="-mt-1.5 text-[13px] text-muted-foreground">
        {item.kind === "compare" ? "消しました。次からは、比べません。" : FORGOTTEN}
      </p>
    );
  }
  return (
    <>
      <div role="group" aria-label={LABEL[item.status]} className="-mt-1.5 flex min-h-9 items-center gap-2.5 rounded-md bg-tag px-3.5 py-0.5 text-[13px]">
        <span className="flex-none font-bold text-primary">{LABEL[item.status]}</span>
        <span className="min-w-0 flex-1 wrap-anywhere text-foreground">{item.text}</span>
        {onForgotten && (
          <Button
            variant="ghost"
            size="none"
            type="button"
            disabled={busy}
            className="min-h-8 flex-none px-1 font-semibold text-primary underline underline-offset-3 enabled:hover:no-underline disabled:opacity-60"
            onClick={() => void erase()}
          >
            消す
          </Button>
        )}
      </div>
      {failed && (
        <p role="alert" className="-mt-1.5 text-[13px] text-destructive-text">
          消せませんでした。通信を確かめて、もう一度お試しください。
        </p>
      )}
    </>
  );
}
