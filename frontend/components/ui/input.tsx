// shadcn/ui の Input を取り込み、見た目を差し替えた部品（ADR-0040）。フォーカスは、橙の線でなく、枠の色を濃くする。
import { Input as InputPrimitive } from "@base-ui/react/input";
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

function Input({ className, ...props }: ComponentProps<"input">) {
  return (
    <InputPrimitive
      data-slot="input"
      className={cn(
        "min-h-11 w-full rounded-md border border-input bg-transparent px-3 text-[14px] placeholder:text-muted-foreground focus-visible:border-foreground focus-visible:outline-none",
        className,
      )}
      {...props}
    />
  );
}

export { Input };
