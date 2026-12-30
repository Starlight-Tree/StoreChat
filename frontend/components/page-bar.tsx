import Link from "next/link";
import type { ReactNode } from "react";

/** ページの上の帯の見た目。会話のページの帯（home-briefing.tsx の HomeStrip）と、レポート・在庫の推移の帯で同じにする */
export const BAR = "flex flex-none flex-wrap items-center gap-x-4 gap-y-2 border-b border-border-soft py-1.5 pl-7";

/** 帯の「← ホーム」の見た目（ボタンでも、リンクでも使う） */
export const HOME_PILL =
  "-ml-2 flex min-h-7 shrink-0 items-center gap-1.5 rounded-md bg-transparent px-2 text-[12px] font-medium text-muted-foreground no-underline not-disabled:hover:bg-muted not-disabled:hover:text-foreground disabled:opacity-60";

/**
 * レポートと在庫の推移のページの、上の帯（docs/adr/0093-home-link.md）。「← ホーム」に続けて、そのページで使うもの（戻るリンク・選ぶ欄）を置く。
 * 下へ送っても、画面の上に残る。親（PageShell の main）の余白の分だけ、外へ広げる
 */
export function PageBar({ children }: { children?: ReactNode }) {
  return (
    <div data-page-bar className={`${BAR} sticky top-0 z-20 -mx-8 -mt-6 mb-5 bg-background pr-7 max-md:-mx-4 max-md:px-4`}>
      <Link href="/" className={HOME_PILL}>
        <span aria-hidden="true">←</span>
        ホーム
      </Link>
      {children}
    </div>
  );
}
