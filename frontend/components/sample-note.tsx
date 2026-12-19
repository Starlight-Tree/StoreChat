import { cn } from "@/lib/utils";

/** 注記「データはすべて架空のサンプルです。」。文と字の見た目は、ここだけに書く。置く場所（余白・固定）は、使う画面が className で決める */
export function SampleNote({ className }: { className?: string }) {
  return <p className={cn("note text-center text-[12px] text-muted-foreground dark:text-muted-foreground/80", className)}>データはすべて架空のサンプルです。</p>;
}
