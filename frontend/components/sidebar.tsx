"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import type { ConversationSummary } from "@/lib/api";
import { askedAt } from "@/lib/format";
import { ChartIcon, MonitorIcon, MoonIcon, PanelIcon, PlusIcon, SunIcon, UserIcon } from "./icons";
import { Logo } from "./logo";
import { Button } from "./ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

type Theme = "system" | "light" | "dark";

type Props = {
  /** ログイン中のメールアドレス。分からないとき（この版より前にログインしたとき）は出さない */
  email?: string;
  /** 読めるまでは undefined */
  conversations?: ConversationSummary[];
  /** 開いている会話の番号 */
  current?: string;
  /** 開いているページ。「集計」の印（aria-current）に使う。省くと、質問の画面 */
  page?: "chat" | "reports";
  error?: string;
  /** 画面の準備が終わるまで、押せないようにする */
  ready: boolean;
  /** 質問を送っている間、会話を切り替えられないようにする */
  busy: boolean;
  onNew: () => void;
  onOpen: (id: string) => void;
  onLogout: () => void;
};

const THEMES: { value: Theme; name: string; icon: () => React.JSX.Element }[] = [
  { value: "light", name: "ライト", icon: () => <SunIcon /> },
  { value: "dark", name: "ダーク", icon: () => <MoonIcon /> },
  { value: "system", name: "システム", icon: () => <MonitorIcon /> },
];

/** 左の欄。上にアプリ名、中に新しい会話と過去の会話、下にアカウントのメニュー。細い帯に畳める（rail: の指定が、帯のときの見た目）。 */
export function Sidebar({ email, conversations, current, page = "chat", error, ready, busy, onNew, onOpen, onLogout }: Props) {
  // 開閉の見た目は、描画の前に <html data-sidebar> へ入れてある（app/layout.tsx）。ここでは、その印を読む
  const [open, setOpen] = useState(true);
  const [theme, setTheme] = useState<Theme>("system");

  useEffect(() => {
    setOpen(document.documentElement.dataset.sidebar !== "closed");
    try {
      const saved = localStorage.getItem("storechat-theme");
      if (saved === "light" || saved === "dark") setTheme(saved);
    } catch {}
  }, []);

  function toggle() {
    const next = !open;
    setOpen(next);
    document.documentElement.dataset.sidebar = next ? "open" : "closed";
    try {
      localStorage.setItem("storechat-sidebar", next ? "open" : "closed");
    } catch {}
  }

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
    <aside className="sidebar sticky top-0 z-25 flex h-dvh flex-[0_0_16rem] flex-col gap-2 self-start border-r border-border bg-background p-3 rail:basis-14 rail:items-center rail:px-2">
      {/* 畳んだ細い帯のどこを押しても開く（マウス用。キーボードと読み上げは、下の「サイドパネルを開く」ボタン） */}
      <Button variant="ghost" size="none" type="button" className="hidden rail:absolute rail:inset-0 rail:-z-1 rail:block rail:cursor-e-resize rail:p-0" aria-hidden="true" tabIndex={-1} onClick={toggle} />
      <div className="flex items-center justify-between gap-1 pt-1 pb-3 rail:pointer-events-none rail:flex-col">
        <span className="brand flex items-center gap-2 px-1 text-[16.8px] leading-[1.15] font-extrabold text-foreground rail:hidden">
          <Logo size={24} />
          <span>StoreChat</span>
        </span>
        {/* 畳んだ帯では、ロゴが開くボタンになる。カーソルを当てると、開くアイコンに替わる（MixSim と同じ） */}
        <Button
          variant="ghost"
          size="none"
          type="button"
          className="group grid size-8 flex-none place-items-center rounded-[0.4rem] p-0 text-muted-foreground hover:bg-muted hover:text-foreground rail:pointer-events-auto rail:text-strong rail:hover:text-strong rail:[&>svg]:hidden rail:hover:[&>svg]:block rail:focus-visible:[&>svg]:block"
          aria-label={open ? "サイドパネルを閉じる" : "サイドパネルを開く"}
          title={open ? undefined : "サイドパネルを開く"}
          aria-expanded={open}
          onClick={toggle}
        >
          <span className="rail-logo hidden rail:grid rail:group-hover:hidden rail:group-focus-visible:hidden">
            <Logo size={24} />
          </span>
          <PanelIcon />
        </Button>
      </div>

      <Button
        variant="ghost"
        size="none"
        type="button"
        className="flex h-8 w-full items-center gap-[11px] rounded-[0.6rem] border border-border px-[7px] text-[14px] text-foreground enabled:hover:bg-muted disabled:opacity-60 rail:pointer-events-auto rail:w-8 rail:justify-center rail:border-transparent rail:p-0"
        disabled={!ready || busy}
        onClick={onNew}
      >
        <PlusIcon />
        <span className="rail:sr-only">新しい会話</span>
      </Button>
      {/* 集計のページへの入口。選んでいるときは枠が付く。畳んだ帯では、アイコンだけ */}
      <Link
        href="/reports"
        aria-current={page === "reports" ? "page" : undefined}
        className="flex h-8 w-full items-center gap-[11px] rounded-[0.6rem] border border-transparent px-[7px] text-[14px] text-foreground no-underline hover:bg-muted aria-[current=page]:border-border aria-[current=page]:bg-card aria-[current=page]:font-semibold rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
      >
        <ChartIcon />
        <span className="rail:sr-only">集計</span>
      </Link>
      {error && (
        <p className="px-1 text-[14px] text-destructive rail:hidden" role="alert">
          {error}
        </p>
      )}

      <nav className="mt-[13px] flex min-h-0 flex-[1_1_0] flex-col border-t border-border pt-2.5 rail:hidden" aria-label="過去の会話">
        <h2 className="px-[0.6rem] pb-2 text-[0.8rem] font-semibold text-muted-foreground">会話の履歴</h2>
        {conversations?.length === 0 && <p className="px-[0.6rem] text-[12.5px] leading-[1.6] text-muted-foreground">会話をすると、ここに並びます。</p>}
        <ul className="flex min-h-0 flex-[1_1_0] flex-col gap-[0.15rem] overflow-y-auto p-0.5">
          {conversations?.map((item) => (
            <li key={item.conversation_id}>
              <Button
                variant="ghost"
                size="none"
                type="button"
                className="history-item flex w-full min-w-0 flex-col rounded-md px-[0.6rem] py-[0.4rem] text-left text-body enabled:hover:bg-muted disabled:opacity-60 aria-[current=true]:text-foreground aria-[current=true]:shadow-[0_0_0_1px_var(--border)]"
                title={item.title}
                aria-current={item.conversation_id === current}
                disabled={!ready || busy}
                onClick={() => onOpen(item.conversation_id)}
              >
                <span className="line-clamp-2 text-[0.9rem] leading-[1.4] wrap-anywhere">{item.title}</span>
                <span className="history-time text-[0.75rem] text-muted-foreground">{askedAt(item.last_asked_at)}</span>
              </Button>
            </li>
          ))}
        </ul>
      </nav>

      <div className="relative rail:pointer-events-none rail:mt-auto">
        <Popover>
          <PopoverTrigger
            render={<Button variant="ghost" size="none" />}
            className="flex h-8 w-full items-center gap-[11px] rounded-[0.6rem] px-2 text-[14px] text-foreground enabled:hover:bg-muted disabled:opacity-60 aria-expanded:bg-muted rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
            disabled={!ready}
          >
            <span className="grid size-6 flex-none place-items-center rounded-full bg-muted text-muted-foreground">
              <UserIcon size={14} />
            </span>
            <span className="min-w-0 truncate text-left rail:sr-only">{email ?? "アカウント"}</span>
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
            <Button variant="ghost" size="none" type="button" className="w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" onClick={onLogout}>
              ログアウト
            </Button>
          </PopoverContent>
        </Popover>
      </div>
    </aside>
  );
}
