// shadcn/ui の Textarea を取り込み、見た目を差し替えた部品（ADR-0040）。枠は、使う側が持つ。
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

function Textarea({ className, ...props }: ComponentProps<"textarea">) {
  return (
    <textarea
      data-slot="textarea"
      className={cn("w-full resize-none border-0 bg-transparent outline-none placeholder:text-muted-foreground", className)}
      {...props}
    />
  );
}

export { Textarea };
