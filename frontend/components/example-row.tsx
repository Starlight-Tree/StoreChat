"use client";

import { useEffect, useRef, useState } from "react";

/**
 * 質問の例を、横 1 行に並べる。はみ出した分は、指やトラックパッドで横に送る。
 * 続きがある側だけ、端をぼかす。キーボードは Tab でたどれる。
 */
export function ExampleRow({ examples, disabled, onPick }: { examples: string[]; disabled: boolean; onPick: (example: string) => void }) {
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

  return (
    <div ref={row} className="examples" role="group" aria-label="質問の例" data-left={more.left || undefined} data-right={more.right || undefined} onScroll={measure}>
      {examples.map((example) => (
        <button
          key={example}
          type="button"
          className="chip"
          disabled={disabled}
          onClick={() => onPick(example)}
          // キーボードで移った例は、全部見える位置へ送る。マウスで押すときは動かさない（押す先がずれる）
          onFocus={(event) => {
            if (event.currentTarget.matches(":focus-visible")) event.currentTarget.scrollIntoView({ block: "nearest", inline: "nearest" });
          }}
        >
          {example}
        </button>
      ))}
    </div>
  );
}
