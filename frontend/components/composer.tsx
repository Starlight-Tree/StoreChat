"use client";

import { useLayoutEffect, type FormEvent, type KeyboardEvent, type RefObject } from "react";
import { ArrowUpIcon, GuideIcon } from "./icons";

/** 質問の長さの上限（API と同じ）。 */
export const QUESTION_LIMIT = 500;
/** 残りがこの数以下になったら、残りの数を出す。 */
const SHOW_REMAINING = 50;

type Props = {
  value: string;
  onChange: (value: string) => void;
  onSubmit: () => void;
  inputRef: RefObject<HTMLTextAreaElement | null>;
  /** 画面の準備が終わる前に、送られないようにする */
  ready: boolean;
  sending: boolean;
  /** 会話が始まったあと（続けて質問するとき）。入力欄の案内を変える */
  follow: boolean;
  /** ガイドで調べる、の入口 */
  guide: { open: boolean; disabled: boolean; onToggle: () => void };
};

/** 質問の入力欄。文章に合わせて高さが伸びる。Enter で送り、Shift+Enter で改行する。 */
export function Composer({ value, onChange, onSubmit, inputRef, ready, sending, follow, guide }: Props) {
  const remaining = QUESTION_LIMIT - value.length;

  // 文章の行数に合わせて、高さを決める（上限は CSS の max-height）
  useLayoutEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    input.style.height = "auto";
    input.style.height = `${input.scrollHeight}px`;
  }, [value, inputRef]);

  function submit(event: FormEvent) {
    event.preventDefault();
    onSubmit();
  }

  function keyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    // 変換の確定の Enter では、送らない
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  return (
    <form className="composer" method="post" onSubmit={submit}>
      <textarea
        id="question"
        ref={inputRef}
        rows={1}
        aria-label="質問を入力"
        aria-describedby={remaining <= SHOW_REMAINING ? "question-remaining" : undefined}
        placeholder={follow ? "続けて質問する…" : "質問してみましょう…"}
        maxLength={QUESTION_LIMIT}
        value={value}
        disabled={!ready}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={keyDown}
      />
      <div className="composer-bar">
        <button type="button" className="guide-toggle" aria-expanded={guide.open} aria-controls="guide" disabled={guide.disabled} onClick={guide.onToggle}>
          <GuideIcon />
          <span>ガイドで調べる</span>
        </button>
        {remaining <= SHOW_REMAINING && (
          <span id="question-remaining" className="remaining">
            あと {remaining} 文字
          </span>
        )}
        <button type="submit" className="send" aria-label="送信" disabled={sending || !value.trim()}>
          <ArrowUpIcon />
        </button>
      </div>
    </form>
  );
}
