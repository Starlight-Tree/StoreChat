"use client";

import type { CSSProperties, ReactNode } from "react";
import { cn } from "@/lib/utils";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

/**
 * 説明のある言葉。カーソルを当てるか、押す（Enter・Space も）と、点線の下線と、短い説明が出る。ふだんは、下線を出さない（docs/adr/0091-past-order-points.md）。
 * Tooltip はタッチでは開かないので、Popover を使う
 */
export function Term({ children, help, label, className, style }: { children?: ReactNode; help: string; /** 字を中に置かないときの名前 */ label?: string; className?: string; style?: CSSProperties }) {
  return (
    <Popover>
      <PopoverTrigger openOnHover delay={150} aria-label={label} style={style}
        className={cn("cursor-help border-b border-dotted border-transparent outline-none hover:border-current focus-visible:border-current focus-visible:ring-2 focus-visible:ring-ring", className)}>
        {children}
      </PopoverTrigger>
      <PopoverContent side="top" sideOffset={6} className="max-w-[280px] px-3 py-2 text-[12px] leading-[1.6]">{help}</PopoverContent>
    </Popover>
  );
}
