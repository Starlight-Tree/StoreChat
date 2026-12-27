"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import type { Account } from "@/lib/session";
import { DisplayNameDialog } from "./display-name-dialog";
import { MonitorIcon, MoonIcon, SunIcon, UserIcon } from "./icons";
import type { Page } from "./sidebar";
import { Button } from "./ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

type Theme = "system" | "light" | "dark";

const THEMES: { value: Theme; name: string; icon: () => React.JSX.Element }[] = [
  { value: "light", name: "ライト", icon: () => <SunIcon /> },
  { value: "dark", name: "ダーク", icon: () => <MoonIcon /> },
  { value: "system", name: "システム", icon: () => <MonitorIcon /> },
];

/**
 * 左の欄の下の、アカウントのメニュー（メールアドレス・表示名と変更・テーマ・覚えている設定・利用状況・調べた質問・ログアウト）。
 * open は、左の欄が開いているか（メニューを出す向きに使う）。
 */
export function AccountMenu({
  open,
  ready,
  email,
  displayName,
  canRename,
  canSeeUsage,
  canReview,
  page,
  onLogout,
}: Account & {
  open: boolean;
  ready: boolean;
  page: Page;
  onLogout: () => void;
}) {
  const [theme, setTheme] = useState<Theme>("system");
  const [accountMenu, setAccountMenu] = useState(false);
  const [renaming, setRenaming] = useState(false);

  useEffect(() => {
    try {
      const saved = localStorage.getItem("storechat-theme");
      if (saved === "light" || saved === "dark") setTheme(saved);
    } catch {}
  }, []);

  function chooseTheme(next: Theme) {
    setTheme(next);
    const root = document.documentElement;
    try {
      if (next === "system") {
        delete root.dataset.theme;
        localStorage.removeItem("storechat-theme");
      } else {
        root.dataset.theme = next;
        localStorage.setItem("storechat-theme", next);
      }
    } catch {}
  }

  return (
    <div className="relative -mt-2 border-t border-border pt-2 rail:pointer-events-none rail:mt-auto rail:border-t-0 rail:pt-0">
      <Popover open={accountMenu} onOpenChange={setAccountMenu}>
        <PopoverTrigger
          render={<Button variant="ghost" size="none" />}
          className="flex h-8 w-full items-center gap-[9px] rounded-[0.6rem] px-2 text-[14px] text-foreground/95 enabled:hover:bg-muted disabled:opacity-60 aria-expanded:bg-muted rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
          disabled={!ready}
        >
          <span className="grid size-[18px] flex-none place-items-center rounded-full bg-muted/45 text-muted-foreground rail:size-6 rail:bg-muted">
            <UserIcon size={13} />
          </span>
          <span className="min-w-0 flex-1 overflow-hidden text-left whitespace-nowrap [mask-image:linear-gradient(to_right,#000_calc(100%-1.25rem),transparent)] rail:sr-only">
            {displayName ?? "アカウント"}
          </span>
        </PopoverTrigger>
        {/* 開いた欄では上に（欄の幅で）、帯では右に出す */}
        <PopoverContent
          aria-label="アカウント"
          side={open ? "top" : "right"}
          align={open ? "center" : "end"}
          sideOffset={open ? 5.6 : 16}
          className={`rounded-[0.9rem] p-[0.4rem] text-[14.4px] leading-[1.4] ${open ? "w-(--anchor-width)" : "w-56"}`}
        >
          {email && <p className="px-3 py-[0.35rem] text-[12.8px] wrap-anywhere text-muted-foreground">{email}</p>}
          <div className="flex items-center justify-between gap-2 px-3 py-[0.3rem]">
            <span className="flex min-w-0 flex-col">
              <span className="text-[12.8px] text-muted-foreground">表示名</span>
              <span className="wrap-anywhere">{displayName ?? "アカウント"}</span>
            </span>
            {canRename && (
              <Button
                variant="ghost"
                size="none"
                type="button"
                className="shrink-0 rounded-md px-2 py-1 text-[13px] text-muted-foreground hover:bg-muted hover:text-foreground"
                onClick={() => {
                  setAccountMenu(false);
                  setRenaming(true);
                }}
              >
                変更
              </Button>
            )}
          </div>
          <div className="flex items-center justify-between gap-2 px-3 py-[0.3rem]" role="group" aria-label="テーマ">
            <span aria-hidden="true">テーマ</span>
            <span className="flex gap-[0.1rem]">
              {THEMES.map(({ value, name, icon }) => (
                <Button
                  key={value}
                  variant="ghost"
                  size="none"
                  type="button"
                  className="inline-flex size-[1.9rem] items-center justify-center rounded-md p-0 text-muted-foreground hover:text-foreground aria-pressed:bg-muted aria-pressed:text-foreground"
                  aria-label={name}
                  title={name}
                  aria-pressed={theme === value}
                  onClick={() => chooseTheme(value)}
                >
                  {icon()}
                </Button>
              ))}
            </span>
          </div>
          <Link href="/preferences" className="block w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" aria-current={page === "preferences" ? "page" : undefined}>
            覚えている設定
          </Link>
          {canSeeUsage && (
            <Link href="/usage" className="block w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" aria-current={page === "usage" ? "page" : undefined}>
              利用状況
            </Link>
          )}
          {canReview && (
            <Link href="/explorations" className="block w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" aria-current={page === "explorations" ? "page" : undefined}>
              調べた質問
            </Link>
          )}
          <Button variant="ghost" size="none" type="button" className="w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" onClick={onLogout}>
            ログアウト
          </Button>
        </PopoverContent>
      </Popover>
      <DisplayNameDialog open={renaming} onOpenChange={setRenaming} current={displayName ?? ""} />
    </div>
  );
}
