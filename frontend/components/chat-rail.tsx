"use client";

import { useEffect, useState, type RefObject } from "react";
import { Button } from "./ui/button";

// 会話の左端の目印。自分の発言ごとに短い線を 1 本、縦に並べる（MixSim の chat-rail.ts と同じ動き）。
// 押すと、その発言（時刻の表示があれば、そこ）へ移動する。いま見えている位置の線は、濃くする。
// 発言が 3 つ未満のときと、画面が狭くて会話の列の左に置けないときは出さない。

const MIN_MESSAGES = 3;
/** 線を置くために、欄の左端から会話の文字まで要る余白（px） */
const MIN_ROOM = 72;
/** 欄の左端から線までの距離（px） */
const EDGE = 8;

type Props = {
  /** 会話を入れる要素 */
  conversation: RefObject<HTMLElement | null>;
  /** 会話の中身が変わるたびに、違う値にする */
  revision: unknown;
};

const messagesIn = (root: HTMLElement) => [...root.querySelectorAll<HTMLElement>(".question")];

export function ChatRail({ conversation, revision }: Props) {
  const [texts, setTexts] = useState<string[]>([]);
  const [left, setLeft] = useState<number>();
  const [active, setActive] = useState(0);

  useEffect(() => {
    const root = conversation.current;
    const viewport = root?.parentElement;
    if (!root || !viewport) return;
    const messages = messagesIn(root);
    setTexts(messages.map((message) => message.textContent?.trim() ?? ""));

    // 出すか、どこに置くか
    function place() {
      const area = viewport!.getBoundingClientRect().left;
      const text = root!.getBoundingClientRect().left + Number.parseFloat(getComputedStyle(root!).paddingLeft);
      setLeft(messages.length >= MIN_MESSAGES && text - area >= MIN_ROOM ? Math.round(area + EDGE) : undefined);
    }
    // いま見えている位置: 会話の欄の上から 35% の線を越えた、最後の発言
    function mark() {
      const line = viewport!.getBoundingClientRect().top + viewport!.clientHeight * 0.35;
      setActive(messages.reduce((found, message, index) => (message.getBoundingClientRect().top <= line ? index : found), 0));
    }
    place();
    mark();

    // 左の欄の開閉でも、置き場が変わる
    const resized = new ResizeObserver(place);
    resized.observe(viewport);
    window.addEventListener("resize", place);
    viewport.addEventListener("scroll", mark, { passive: true });
    return () => {
      resized.disconnect();
      window.removeEventListener("resize", place);
      viewport.removeEventListener("scroll", mark);
    };
  }, [conversation, revision]);

  function go(index: number) {
    const message = conversation.current && messagesIn(conversation.current)[index];
    if (!message) return;
    // 吹き出しの直前は、読み上げ用の見出し。時刻は、その前
    const before = message.closest('[data-slot="message"]')?.previousElementSibling?.previousElementSibling;
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    (before?.classList.contains("sent-at") ? before : message).scrollIntoView({ block: "start", behavior: calm ? "auto" : "smooth" });
  }

  if (left === undefined) return null;
  return (
    <nav className="fixed top-1/2 z-5 flex max-h-[70vh] [transform:translateY(-50%)] flex-col overflow-y-auto [scrollbar-width:none]" aria-label="会話の発言" style={{ left }}>
      {texts.map((text, index) => (
        // 押せる大きさは 24px 四方（WCAG 2.5.8）。見える線は、いまの位置と、当てた線を濃くする
        <Button
          key={index}
          variant="ghost"
          size="none"
          type="button"
          className="group flex size-[24px] flex-none items-center p-0 focus-visible:-outline-offset-3"
          title={text}
          aria-label={`${index + 1} 番目の発言へ移動: ${text}`}
          aria-current={index === active ? "location" : undefined}
          onClick={() => go(index)}
        >
          <span className="h-[1.5px] w-[7px] rounded-full bg-muted-foreground opacity-55 group-hover:bg-foreground group-hover:opacity-100 group-aria-[current]:bg-foreground group-aria-[current]:opacity-100" />
        </Button>
      ))}
    </nav>
  );
}
