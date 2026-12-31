"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import type { AskItem } from "@/lib/report-summary";
import { Button } from "./ui/button";

/** 続きがある側の端だけを、ぼかす */
const FADE =
  "data-left:[mask-image:linear-gradient(to_right,transparent,#000_32px)] data-right:[mask-image:linear-gradient(to_left,transparent,#000_32px)] data-left:data-right:[mask-image:linear-gradient(to_right,transparent,#000_32px,#000_calc(100%-32px),transparent)]";

/**
 * 質問のボタンを、横 1 行に並べる。押すと、その質問を送る。はみ出した分は、指やトラックパッドで横に送る。
 * 続きがある側だけ、端をぼかす。キーボードは Tab でたどれる。質問のボタンは、枠が灰色で、文字は標準の色。asking は、右のパネルでいま答えている質問（色を付ける）。link は、ページへのリンク（質問ではないので、リンクの青い文字）。linkAt 番目に置く（省くと最後）。
 */
export function ExampleRow({ asks, disabled, onSend, label = "質問の例", link, linkAt = asks.length, asking }: { asks: AskItem[]; asking?: string; disabled: boolean; onSend: (question: string) => void; label?: string; link?: { name: string; href: string }; linkAt?: number }) {
  const row = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ left: false, right: false });

  function measure() {
    const element = row.current;
    if (!element) return;
    const left = element.scrollLeft > 1;
    const right = element.scrollLeft + element.clientWidth < element.scrollWidth - 1;
    setMore((now) => (now.left === left && now.right === right ? now : { left, right }));
  }

  useEffect(() => {
    // 幅が変わると、続きの有無も変わる。監視を始めた時にも 1 回呼ばれる
    const observer = new ResizeObserver(measure);
    if (row.current) observer.observe(row.current);
    return () => observer.disconnect();
  }, []);

  const button = ({ name, question }: AskItem) => (
    <Button
      key={name}
      type="button"
      variant="outline"
      size="none"
      className="min-h-10 flex-none rounded-full px-4 text-[13px] font-medium whitespace-nowrap text-foreground aria-[current=true]:border-primary aria-[current=true]:bg-tag"
      aria-current={question === asking || undefined}
      disabled={disabled}
      onClick={() => onSend(question)}
      // キーボードで移った例は、全部見える位置へ送る。マウスで押すときは動かさない（押す先がずれる）
      onFocus={(event) => {
        if (event.currentTarget.matches(":focus-visible")) event.currentTarget.scrollIntoView({ block: "nearest", inline: "nearest" });
      }}
    >
      {name}
    </Button>
  );

  return (
    <div
      ref={row}
      // p は焦点の枠が切れないための余白。左右はその分を外へ出して、まとめの文の端にそろえる。scroll-px は、キーボードで移った例がぼかしに隠れないように
      className={`-mx-[5px] flex scroll-px-8 gap-2 overflow-x-auto overscroll-x-contain p-[5px] [scrollbar-width:none] ${FADE}`}
      role="group"
      aria-label={label}
      data-left={more.left || undefined}
      data-right={more.right || undefined}
      onScroll={measure}
    >
      {asks.slice(0, linkAt).map(button)}
      {link && (
        <Link href={link.href} className="flex min-h-10 flex-none items-center rounded-full border border-border px-4 text-[13px] font-medium whitespace-nowrap text-primary hover:bg-muted">
          {link.name}
        </Link>
      )}
      {asks.slice(linkAt).map(button)}
    </div>
  );
}
