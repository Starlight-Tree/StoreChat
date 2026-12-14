"use client";

import { useEffect, useState, type RefObject } from "react";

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
    if (!root) return;
    const messages = messagesIn(root);
    setTexts(messages.map((message) => message.textContent?.trim() ?? ""));

    // 出すか、どこに置くか
    function place() {
      const area = root!.parentElement!.getBoundingClientRect().left;
      const text = root!.getBoundingClientRect().left + Number.parseFloat(getComputedStyle(root!).paddingLeft);
      setLeft(messages.length >= MIN_MESSAGES && text - area >= MIN_ROOM ? Math.round(area + EDGE) : undefined);
    }
    // いま見えている位置: 画面の上から 35% の線を越えた、最後の発言
    function mark() {
      const line = window.innerHeight * 0.35;
      setActive(messages.reduce((found, message, index) => (message.getBoundingClientRect().top <= line ? index : found), 0));
    }
    place();
    mark();

    // 左の欄の開閉でも、置き場が変わる
    const resized = new ResizeObserver(place);
    resized.observe(root.parentElement!);
    window.addEventListener("resize", place);
    window.addEventListener("scroll", mark, { passive: true });
    return () => {
      resized.disconnect();
      window.removeEventListener("resize", place);
      window.removeEventListener("scroll", mark);
    };
  }, [conversation, revision]);

  function go(index: number) {
    const message = conversation.current && messagesIn(conversation.current)[index];
    if (!message) return;
    // 発言の直前は、読み上げ用の見出し。時刻は、その前
    const before = message.previousElementSibling?.previousElementSibling;
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    (before?.classList.contains("sent-at") ? before : message).scrollIntoView({ block: "start", behavior: calm ? "auto" : "smooth" });
  }

  if (left === undefined) return null;
  return (
    <nav className="chat-rail" aria-label="会話の発言" style={{ left }}>
      {texts.map((text, index) => (
        <button
          key={index}
          type="button"
          className="chat-rail-tick"
          title={text}
          aria-label={`${index + 1} 番目の発言へ移動: ${text}`}
          aria-current={index === active ? "location" : undefined}
          onClick={() => go(index)}
        >
          <span />
        </button>
      ))}
    </nav>
  );
}
