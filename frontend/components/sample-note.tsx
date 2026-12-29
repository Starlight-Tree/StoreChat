import { cn } from "@/lib/utils";

/** 注記「データはすべて架空のサンプルです。」。文と字の見た目は、ここだけに書く。置く場所（余白・固定）は、使う画面が className で決める */
/** 画面の下に貼り付けるときは、下の影（1px）も付ける。大きさの端数で、注記の下に 1px のすき間ができ、後ろの中身が見えるため */
export function SampleNote({ className }: { className?: string }) {
  return <p className={cn("note text-center text-[12px] text-muted-foreground dark:text-muted-foreground/80", className)}>データはすべて架空のサンプルです。</p>;
}
