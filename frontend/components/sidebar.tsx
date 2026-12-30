"use client";

import Link from "next/link";
import { useEffect, useState, type MouseEvent } from "react";
import type { ConversationSummary } from "@/lib/api";
import type { Account } from "@/lib/session";
import { AccountMenu } from "./account-menu";
import { ChartIcon, ChevronDownIcon, HomeIcon, PanelIcon, PlusIcon } from "./icons";
import { Logo } from "./logo";
import { SessionList } from "./session-list";
import { VIEWS, type ViewId } from "./report-views";
import { Button } from "./ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

/** 左の欄のある画面。home は最初の画面、chat は会話のページ */
export type Page = "home" | "chat" | "reports" | "usage" | "explorations" | "preferences";

type Props = Account & {
  /** 読めるまでは undefined */
  conversations?: ConversationSummary[];
  /** 開いている会話の番号 */
  current?: string;
  /** 開いているページ。「ホーム」と「レポート」の印（aria-current）に使う。省くと、会話のページ */
  page?: Page;
  /** 集計で開いているページ。「レポート」の区画の印に使う */
  reportView?: ViewId;
  /** 集計で選んでいる月と店舗（?month=&store_id=）。別のタブで開くリンクに残す */
  reportQuery?: string;
  /** 集計のページで、左の欄から表示を替える。省くと、集計のページへ移る */
  onReportView?: (view: ViewId) => void;
  error?: string;
  /** 画面の準備が終わるまで、押せないようにする */
  ready: boolean;
  /** 質問を送っている間、会話を切り替えられないようにする */
  busy: boolean;
  onNew: () => void;
  onOpen: (id: string) => void;
  /** 会話を削除する。できたら true */
  onDelete: (id: string) => Promise<boolean>;
  onLogout: () => void;
};

/** 左の欄。上にアプリ名、中にホーム・新しいセッション・過去のセッション、下に「レポート」の区画とアカウントのメニュー。細い帯に畳める（rail: の指定が、帯のときの見た目）。 */
export function Sidebar({ conversations, current, page = "chat", reportView, reportQuery = "", onReportView, error, ready, busy, onNew, onOpen, onDelete, onLogout, ...account }: Props) {
  // 開閉の見た目は、描画の前に <html data-sidebar> へ入れてある（app/layout.tsx）。ここでは、その印を読む
  const [open, setOpen] = useState(true);
  const [reportsOpen, setReportsOpen] = useState(true);
  const [sessionsOpen, setSessionsOpen] = useState(true);
  const [railMenu, setRailMenu] = useState(false);

  useEffect(() => {
    setOpen(document.documentElement.dataset.sidebar !== "closed");
    setReportsOpen(document.documentElement.dataset.reports !== "closed");
    setSessionsOpen(document.documentElement.dataset.sessions !== "closed");
  }, []);

  // 左の欄と区画の開閉。見た目は <html data-…> で決め、次に開いたときも同じにする
  function toggleSaved(name: "sidebar" | "reports" | "sessions", open: boolean, setOpen: (next: boolean) => void) {
    const next = open ? "closed" : "open";
    setOpen(!open);
    document.documentElement.dataset[name] = next;
    try {
      localStorage.setItem(`storechat-${name}`, next);
    } catch {}
  }

  const toggle = () => toggleSaved("sidebar", open, setOpen);

  // 最初の画面へ戻る（docs/adr/0093-home-link.md）。動きは「新しいセッション」と同じ。別のタブで開く操作は、リンクのまま（onNavigate は呼ばれない）
  const toHome = {
    href: "/",
    "aria-disabled": busy || undefined,
    onNavigate: (event: { preventDefault: () => void }) => {
      event.preventDefault();
      if (!busy) onNew();
    },
  };

  // 集計のページでは、読み直さずに表示だけ替える（選んだ月と店舗が残る）。別のタブで開く操作は、そのままにする
  function openView(event: MouseEvent<HTMLAnchorElement>, view: ViewId) {
    setRailMenu(false);
    if (!onReportView || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    onReportView(view);
  }

  // 集計の 4 つのページへのリンク。下の区画と、畳んだ帯のメニューで使う
  const reportLinks = VIEWS.map(({ id, name }) => (
    <Link
      key={id}
      href={`/reports${reportQuery}#${id}`}
      aria-current={page === "reports" && reportView === id ? "page" : undefined}
      className="flex h-8 flex-none items-center rounded-md pr-2 pl-[1.4rem] text-[13px] text-foreground no-underline hover:bg-muted aria-[current=page]:bg-card aria-[current=page]:font-semibold aria-[current=page]:shadow-[0_0_0_1px_var(--border)]"
      onClick={(event) => openView(event, id)}
    >
      {name}
    </Link>
  ));

  return (
    <aside className="sidebar sticky top-0 z-25 flex h-dvh flex-[0_0_17.5rem] flex-col gap-2 self-start border-r border-border bg-background p-3 rail:basis-14 rail:items-center rail:px-2">
      {/* 畳んだ細い帯のどこを押しても開く（マウス用。キーボードと読み上げは、下の「サイドパネルを開く」ボタン） */}
      <Button variant="ghost" size="none" type="button" className="hidden rail:absolute rail:inset-0 rail:-z-1 rail:block rail:cursor-e-resize rail:p-0" aria-hidden="true" tabIndex={-1} onClick={toggle} />
      <div className="flex items-center justify-between gap-1 pb-3 rail:pointer-events-none rail:flex-col">
        <Link {...toHome} className="brand rounded-md pr-1 pl-[9px] text-[16px] leading-[1.15] font-medium tracking-[-0.01em] text-foreground no-underline rail:hidden">StoreChat</Link>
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
          <PanelIcon size={15} />
        </Button>
      </div>

      <Link
        {...toHome}
        aria-current={page === "home" ? "page" : undefined}
        title={open ? undefined : "ホーム"}
        className="flex h-8 w-full flex-none items-center gap-[11px] rounded-[0.6rem] px-[7px] text-[13px] text-foreground no-underline hover:bg-muted aria-disabled:opacity-60 aria-[current=page]:bg-card aria-[current=page]:font-semibold aria-[current=page]:shadow-[0_0_0_1px_var(--border)] rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
      >
        <HomeIcon />
        <span className="rail:sr-only">ホーム</span>
      </Link>
      <Button
        variant="ghost"
        size="none"
        type="button"
        className="flex h-8 w-full items-center gap-[11px] rounded-[0.6rem] px-[7px] text-[13px] text-foreground enabled:hover:bg-muted disabled:opacity-60 rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
        disabled={!ready || busy}
        onClick={onNew}
      >
        <PlusIcon />
        <span className="rail:sr-only">新しいセッション</span>
      </Button>
      {/* 畳んだ帯だけの、集計の入口。押すと、4 つのページを選べる（開いているときは、下の「レポート」の区画） */}
      <Popover open={railMenu} onOpenChange={setRailMenu}>
        <PopoverTrigger
          render={<Button variant="ghost" size="none" />}
          className="hidden size-8 flex-none items-center justify-center rounded-[0.6rem] border border-transparent p-0 text-foreground enabled:hover:bg-muted aria-[current=page]:border-border aria-[current=page]:bg-card rail:pointer-events-auto rail:flex"
          aria-label="レポート"
          title="レポート"
          aria-current={page === "reports" ? "page" : undefined}
        >
          <ChartIcon />
        </PopoverTrigger>
        <PopoverContent aria-label="レポート" side="right" align="start" sideOffset={16} className="w-44 rounded-[0.9rem] p-[0.4rem]">
          <nav aria-label="レポートのページ" className="flex flex-col gap-[0.15rem] p-0.5">
            {reportLinks}
          </nav>
        </PopoverContent>
      </Popover>
      {error && (
        <p className="px-1 text-[13px] text-destructive rail:hidden" role="alert">
          {error}
        </p>
      )}

      <SessionList
        conversations={conversations}
        current={current}
        ready={ready}
        busy={busy}
        sessionsOpen={sessionsOpen}
        onToggle={() => toggleSaved("sessions", sessionsOpen, setSessionsOpen)}
        onOpen={onOpen}
        onDelete={onDelete}
      />

      {/* レポートの区画。下に固定して、見出しで畳む（VS Code の「タイムライン」の形） */}
      <div className="border-t border-border rail:hidden">
        <Button
          variant="ghost"
          size="none"
          type="button"
          className="flex h-7 w-full items-center justify-start gap-1 rounded-md px-1 py-0 text-[0.8rem] font-normal text-muted-foreground focus-visible:bg-muted focus-visible:outline-none"
          aria-expanded={reportsOpen}
          aria-controls="report-links"
          onClick={() => toggleSaved("reports", reportsOpen, setReportsOpen)}
        >
          <span className="flex text-muted-foreground reports-closed:-rotate-90">
            <ChevronDownIcon />
          </span>
          レポート
        </Button>
        <nav id="report-links" aria-label="レポート" className="flex flex-col gap-[0.15rem] p-0.5 pb-1.5 reports-closed:hidden">
          {reportLinks}
        </nav>
      </div>

      <AccountMenu
        {...account}
        open={open}
        ready={ready}
        page={page}
        onLogout={onLogout}
      />
    </aside>
  );
}
