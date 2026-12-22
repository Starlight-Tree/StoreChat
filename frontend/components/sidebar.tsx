"use client";

import Link from "next/link";
import { useEffect, useState, type MouseEvent } from "react";
import type { ConversationSummary } from "@/lib/api";
import { askedAt } from "@/lib/format";
import { DisplayNameDialog } from "./display-name-dialog";
import { ChartIcon, ChevronDownIcon, MonitorIcon, MoonIcon, PanelIcon, PlusIcon, SunIcon, UserIcon } from "./icons";
import { Logo } from "./logo";
import { SessionMenu } from "./session-menu";
import { VIEWS, type ViewId } from "./report-views";
import { Button } from "./ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

type Theme = "system" | "light" | "dark";


type Props = {
  /** ログイン中のメールアドレス。分からないとき（この版より前にログインしたとき）は出さない */
  email?: string;
  /** 左下に出す表示名（docs/adr/0049-display-name.md）。分からないときは「アカウント」 */
  displayName?: string;
  /** 表示名を変えられるか（Google で入った人だけ） */
  canRename?: boolean;
  /** メニューに「利用状況」を出すか（本部だけ。docs/adr/0051-role-pages.md） */
  canSeeUsage?: boolean;
  /** 読めるまでは undefined */
  conversations?: ConversationSummary[];
  /** 開いている会話の番号 */
  current?: string;
  /** 開いているページ。「レポート」の印（aria-current）に使う。省くと、質問の画面 */
  page?: "chat" | "reports" | "usage";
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

const THEMES: { value: Theme; name: string; icon: () => React.JSX.Element }[] = [
  { value: "light", name: "ライト", icon: () => <SunIcon /> },
  { value: "dark", name: "ダーク", icon: () => <MoonIcon /> },
  { value: "system", name: "システム", icon: () => <MonitorIcon /> },
];

/** 左の欄。上にアプリ名、中に新しいセッションと過去のセッション、下に「レポート」の区画とアカウントのメニュー。細い帯に畳める（rail: の指定が、帯のときの見た目）。 */
export function Sidebar({ email, displayName, canRename, canSeeUsage, conversations, current, page = "chat", reportView, reportQuery = "", onReportView, error, ready, busy, onNew, onOpen, onDelete, onLogout }: Props) {
  // 開閉の見た目は、描画の前に <html data-sidebar> へ入れてある（app/layout.tsx）。ここでは、その印を読む
  const [open, setOpen] = useState(true);
  const [theme, setTheme] = useState<Theme>("system");
  const [reportsOpen, setReportsOpen] = useState(true);
  const [sessionsOpen, setSessionsOpen] = useState(true);
  const [sessionsScrolled, setSessionsScrolled] = useState(false);
  const [railMenu, setRailMenu] = useState(false);
  const [accountMenu, setAccountMenu] = useState(false);
  const [renaming, setRenaming] = useState(false);

  useEffect(() => {
    setOpen(document.documentElement.dataset.sidebar !== "closed");
    setReportsOpen(document.documentElement.dataset.reports !== "closed");
    setSessionsOpen(document.documentElement.dataset.sessions !== "closed");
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

  // 区画の開閉。見た目は <html data-…> で決め、次に開いたときも同じにする
  function saveSection(name: "reports" | "sessions", next: boolean) {
    if (next) delete document.documentElement.dataset[name];
    else document.documentElement.dataset[name] = "closed";
    try {
      localStorage.setItem(`storechat-${name}`, next ? "open" : "closed");
    } catch {}
  }

  function toggleReports() {
    setReportsOpen(!reportsOpen);
    saveSection("reports", !reportsOpen);
  }

  function toggleSessions() {
    setSessionsOpen(!sessionsOpen);
    saveSection("sessions", !sessionsOpen);
  }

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
      className="flex h-8 flex-none items-center rounded-md pr-2 pl-[1.4rem] text-[14px] text-foreground no-underline hover:bg-muted aria-[current=page]:bg-card aria-[current=page]:font-semibold aria-[current=page]:shadow-[0_0_0_1px_var(--border)]"
      onClick={(event) => openView(event, id)}
    >
      {name}
    </Link>
  ));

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
    <aside className="sidebar sticky top-0 z-25 flex h-dvh flex-[0_0_17.5rem] flex-col gap-2 self-start border-r border-border bg-background p-3 rail:basis-14 rail:items-center rail:px-2">
      {/* 畳んだ細い帯のどこを押しても開く（マウス用。キーボードと読み上げは、下の「サイドパネルを開く」ボタン） */}
      <Button variant="ghost" size="none" type="button" className="hidden rail:absolute rail:inset-0 rail:-z-1 rail:block rail:cursor-e-resize rail:p-0" aria-hidden="true" tabIndex={-1} onClick={toggle} />
      <div className="flex items-center justify-between gap-1 pb-3 rail:pointer-events-none rail:flex-col">
        <span className="brand pr-1 pl-[9px] text-[18px] leading-[1.15] font-medium tracking-[-0.01em] text-foreground rail:hidden">StoreChat</span>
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

      <Button
        variant="ghost"
        size="none"
        type="button"
        className="flex h-8 w-full items-center gap-[11px] rounded-[0.6rem] px-[7px] text-[14px] text-foreground enabled:hover:bg-muted disabled:opacity-60 rail:pointer-events-auto rail:w-8 rail:justify-center rail:p-0"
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
        <p className="px-1 text-[14px] text-destructive rail:hidden" role="alert">
          {error}
        </p>
      )}

      <nav className="mt-[13px] mb-2 flex min-h-0 flex-[1_1_0] flex-col pt-2.5 rail:hidden" aria-label="過去の会話">
        <h2 className="pb-1">
          <Button
            variant="ghost"
            size="none"
            type="button"
            className="flex h-7 w-full items-center justify-start gap-1 rounded-md px-[0.6rem] py-0 text-[0.8rem] font-normal text-muted-foreground focus-visible:bg-muted focus-visible:outline-none"
            aria-expanded={sessionsOpen}
            aria-controls="session-list"
            onClick={toggleSessions}
          >
            セッション
            <span className="flex sessions-closed:-rotate-90">
              <ChevronDownIcon />
            </span>
          </Button>
        </h2>
        {conversations?.length === 0 && <p className="px-[0.6rem] text-[12.5px] leading-[1.6] text-muted-foreground sessions-closed:hidden">会話をすると、ここに並びます。</p>}
        {/* スクロールバーは出さない（Perplexity の左の欄と同じ）。続きがあることは端を薄くして示す。上端は、送ったときだけ（半分隠れた行が、空行に見えないように） */}
        <ul
          id="session-list"
          data-scrolled={sessionsScrolled || undefined}
          onScroll={(event) => setSessionsScrolled(event.currentTarget.scrollTop > 0)}
          className="flex min-h-0 flex-[1_1_0] sessions-closed:hidden scroll-pb-6 flex-col gap-[0.15rem] overflow-y-auto p-0.5 pb-6 [mask-image:linear-gradient(to_bottom,black_calc(100%-1.5rem),transparent)] [scrollbar-width:none] data-scrolled:[mask-image:linear-gradient(to_bottom,transparent,black_1.5rem,black_calc(100%-1.5rem),transparent)]"
        >
          {conversations?.map((item) => (
            <li key={item.conversation_id} className="group relative">
              <Button
                variant="ghost"
                size="none"
                type="button"
                className="history-item flex w-full min-w-0 flex-col rounded-md px-[0.6rem] py-[0.4rem] text-left text-body group-focus-within:pr-8 group-hover:pr-8 enabled:hover:bg-muted disabled:opacity-60 aria-[current=true]:text-foreground aria-[current=true]:shadow-[0_0_0_1px_var(--border)]"
                title={`${item.title}\n${askedAt(item.last_asked_at)}`}
                aria-current={item.conversation_id === current}
                disabled={!ready || busy}
                onClick={() => onOpen(item.conversation_id)}
              >
                <span className="line-clamp-1 text-[14px] leading-[1.4] wrap-anywhere">{item.title}</span>
              </Button>
              <SessionMenu title={item.title} disabled={!ready || busy} onDelete={() => onDelete(item.conversation_id)} />
            </li>
          ))}
        </ul>
      </nav>

      {/* レポートの区画。下に固定して、見出しで畳む（VS Code の「タイムライン」の形） */}
      <div className="border-t border-border rail:hidden">
        <Button
          variant="ghost"
          size="none"
          type="button"
          className="flex h-7 w-full items-center justify-start gap-1 rounded-md px-1 py-0 text-[0.8rem] font-normal text-muted-foreground focus-visible:bg-muted focus-visible:outline-none"
          aria-expanded={reportsOpen}
          aria-controls="report-links"
          onClick={toggleReports}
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
            {canSeeUsage && (
              <Link href="/usage" className="block w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" aria-current={page === "usage" ? "page" : undefined}>
                利用状況
              </Link>
            )}
            <Button variant="ghost" size="none" type="button" className="w-full rounded-md px-3 py-[0.45rem] text-left hover:bg-muted" onClick={onLogout}>
              ログアウト
            </Button>
          </PopoverContent>
        </Popover>
        <DisplayNameDialog open={renaming} onOpenChange={setRenaming} current={displayName ?? ""} />
      </div>
    </aside>
  );
}
