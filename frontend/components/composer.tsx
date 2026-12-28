"use client";

import { useLayoutEffect, type FormEvent, type KeyboardEvent, type RefObject } from "react";
import { ArrowUpIcon } from "./icons";
import { Button } from "./ui/button";
import { Textarea } from "./ui/textarea";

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
  /** 商品の名前を入れてもらうとき（商品の候補の「ほかの商品名を入力」のあと） */
  naming: boolean;
};

/** 質問の入力欄。文章に合わせて高さが伸びる。Enter で送り、Shift+Enter で改行する。 */
export function Composer({ value, onChange, onSubmit, inputRef, ready, sending, follow, naming }: Props) {
  const remaining = QUESTION_LIMIT - value.length;

  // 文章の行数に合わせて、高さを決める（上限は、下の max-h）。scrollHeight は整数に丸めた値で、中身（1 行なら 40.4px）より小さいことがある。
  // はみ出すとスクロールバーが出るので、1px 足す
  useLayoutEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    input.style.height = "auto";
    input.style.height = `${input.scrollHeight + 1}px`;
  }, [value, inputRef]);

  function submit(event: FormEvent) {
    event.preventDefault();
    onSubmit();
  }

  function keyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    // 変換の確定の Enter では、送らない。Safari は、変換が終わったあとに届けるので isComposing が false で、keyCode が 229
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  return (
    // 枠は、選んでいる間も薄いまま（どこに打つかは、入力のカーソルで示す）
    <form className="composer grid rounded-[20px] border border-border bg-card" method="post" onSubmit={submit}>
      <Textarea
        id="question"
        ref={inputRef}
        rows={1}
        className="max-h-32 px-5 pt-3.5 text-[16px] leading-[1.65] font-light caret-primary dark:placeholder:text-muted-foreground/80"
        aria-label="質問を入力"
        aria-describedby={remaining <= SHOW_REMAINING ? "question-remaining" : undefined}
        placeholder={naming ? "商品名を入力…" : follow ? "続けて質問する…" : "質問してみましょう…"}
        maxLength={QUESTION_LIMIT}
        value={value}
        disabled={!ready}
        onChange={(event) => onChange(event.target.value)}
        onKeyDown={keyDown}
      />
      <div className="flex items-center justify-end gap-3 pt-1.5 pr-2 pb-2 pl-2.5">
        {remaining <= SHOW_REMAINING && (
          <span id="question-remaining" className="text-[12.5px] text-muted-foreground">
            あと {remaining} 文字
          </span>
        )}
        {/* 送るボタンは、文字色の丸（暗い背景では明るい丸）。最初の画面（会話の前）では、いつも青（docs/adr/0068-home-briefing.md） */}
        <Button
          type="submit"
          size="none"
          className={`grid size-[2.2rem] flex-none place-items-center rounded-full p-0 ${follow ? "bg-foreground enabled:hover:bg-foreground disabled:opacity-45" : "bg-primary text-primary-foreground enabled:hover:bg-primary/90 disabled:opacity-100"}`}
          aria-label="送信"
          title="送信（Enter）"
          disabled={sending || !value.trim()}
        >
          <ArrowUpIcon />
        </Button>
      </div>
    </form>
  );
}
