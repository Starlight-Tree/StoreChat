"use client";

import { useEffect, useRef, useState } from "react";
import type { ProductChoice, ProductChoices } from "@/lib/api";
import { formatAmount } from "@/lib/format";
import { ChevronDownIcon, PencilIcon } from "./icons";
import { Button } from "./ui/button";

/** 初めに出す行の数（合計を含む） */
const SHOWN = 4;
const ROW = "flex min-h-11 w-full items-center px-4 py-1.5 text-left text-[14px] enabled:hover:bg-muted focus-visible:-outline-offset-2";
/** 行の下の線（最後の行のほか） */
const LINE = "border-b border-border-soft";

/** 1 万円以上は、万円に丸める（並びと大きさを比べるための数。正しい数は、選んだ答えに出る） */
const roughAmount = (value: number) => (value >= 10_000 ? `${formatAmount(Math.round(value / 10_000))} 万円` : `${formatAmount(value)}円`);

/** 商品の候補（docs/adr/0071-product-sales.md）。1 枚のカードに、縦に 1 行ずつ。順番は API の順のまま。 */
export function ProductChoicesCard({ choices, onPick, onName }: { choices: ProductChoices; onPick: (choice: ProductChoice) => void; onName: () => void }) {
  const { items, more } = choices;
  const [open, setOpen] = useState(items.length <= SHOWN);
  const next = useRef<HTMLButtonElement>(null);
  const opened = useRef(false);
  // 開くボタンは消えるので、続きの最初の行へ移る
  useEffect(() => {
    if (open && opened.current) next.current?.focus({ preventScroll: true });
  }, [open]);

  return (
    <div className="overflow-hidden rounded-lg border border-border bg-card" role="group" aria-label="商品の候補">
      <p className="flex justify-between gap-4 border-b border-border px-4 py-2.5 text-[13px] text-muted-foreground">
        <span>{choices.title}</span>
        <span className="flex-none">{choices.amount_label}</span>
      </p>
      {(open ? items : items.slice(0, SHOWN)).map((item, i) => (
        <Button key={item.question} ref={i === SHOWN ? next : undefined} variant="ghost" size="none" type="button" className={`${ROW} ${LINE} gap-3 text-foreground`} onClick={() => onPick(item)}>
          <span className={`min-w-0 flex-1 wrap-anywhere ${item.total ? "font-semibold" : ""}`}>{item.label}</span>{" "}
          <span className="flex-none text-[13px] text-muted-foreground tabular-nums">{roughAmount(item.sales_amount)}</span>
        </Button>
      ))}
      {!open && (
        <Button
          variant="ghost"
          size="none"
          type="button"
          className={`${ROW} ${LINE} gap-1.5 text-[13.5px] text-primary`}
          onClick={() => {
            opened.current = true;
            setOpen(true);
          }}
        >
          ほか {formatAmount(items.length - SHOWN + more)} 商品を表示
          <ChevronDownIcon size={14} />
        </Button>
      )}
      {open && more > 0 && <p className={`${LINE} px-4 py-3 text-[13px] text-muted-foreground`}>ほか {formatAmount(more)} 商品は、名前を入力してください。</p>}
      <Button variant="ghost" size="none" type="button" className={`${ROW} gap-2 text-muted-foreground`} onClick={onName}>
        <PencilIcon size={15} />
        ほかの商品名を入力
      </Button>
    </div>
  );
}
