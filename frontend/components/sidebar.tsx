"use client";

import { useEffect, useRef, useState } from "react";
import type { ConversationSummary } from "@/lib/api";
import { askedAt } from "@/lib/format";
import { MonitorIcon, MoonIcon, PanelIcon, PlusIcon, SunIcon, UserIcon } from "./icons";
import { Logo } from "./logo";

type Theme = "system" | "light" | "dark";

type Props = {
  /** ログイン中のメールアドレス。分からないとき（この版より前にログインしたとき）は出さない */
  email?: string;
  /** 読めるまでは undefined */
  conversations?: ConversationSummary[];
  /** 開いている会話の番号 */
  current?: string;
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
  { value: "system", name: "システム", icon: () => <MonitorIcon /> },
  { value: "light", name: "ライト", icon: () => <SunIcon /> },
  { value: "dark", name: "ダーク", icon: () => <MoonIcon /> },
];

/** 左の欄。上にアプリ名、中に新しい会話と過去の会話、下にアカウントのメニュー。細い帯に畳める。 */
export function Sidebar({ email, conversations, current, error, ready, busy, onNew, onOpen, onLogout }: Props) {
  // 開閉の見た目は、描画の前に <html data-sidebar> へ入れてある（app/layout.tsx）。ここでは、その印を読む
  const [open, setOpen] = useState(true);
  const [menu, setMenu] = useState(false);
  const [theme, setTheme] = useState<Theme>("system");
  const account = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    setOpen(document.documentElement.dataset.sidebar !== "closed");
    try {
      const saved = localStorage.getItem("storechat-theme");
      if (saved === "light" || saved === "dark") setTheme(saved);
    } catch {}
  }, []);

  // メニューは、Escape・外を押す・外へ Tab で閉じる
  useEffect(() => {
    if (!menu) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      setMenu(false);
      trigger.current?.focus();
    };
    const onPointer = (event: PointerEvent) => {
      if (!account.current?.contains(event.target as Node)) setMenu(false);
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [menu]);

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
    <aside className="sidebar">
      {/* 畳んだ細い帯のどこを押しても開く（マウス用。キーボードと読み上げは、下の「サイドパネルを開く」ボタン） */}
      <button type="button" className="rail-open" aria-hidden="true" tabIndex={-1} onClick={toggle} />
      <div className="brand-row">
        <span className="brand">
          <Logo size={24} />
          <span className="brand-name">StoreChat</span>
        </span>
        {/* 畳んだ帯では、ロゴが開くボタンになる。カーソルを当てると、開くアイコンに替わる（MixSim と同じ） */}
        <button type="button" className="icon-btn side-toggle" aria-label={open ? "サイドパネルを閉じる" : "サイドパネルを開く"} title={open ? undefined : "サイドパネルを開く"} aria-expanded={open} onClick={toggle}>
          <span className="rail-logo">
            <Logo size={24} />
          </span>
          <PanelIcon />
        </button>
      </div>

      <button type="button" className="new-chat" disabled={!ready || busy} onClick={onNew}>
        <PlusIcon />
        <span className="label">新しい会話</span>
      </button>
      {error && (
        <p className="error side-error" role="alert">
          {error}
        </p>
      )}

      <nav className="history" aria-label="過去の会話">
        <h2 className="history-head">会話の履歴</h2>
        {conversations?.length === 0 && <p className="history-note">会話をすると、ここに並びます。</p>}
        <ul>
          {conversations?.map((item) => (
            <li key={item.conversation_id}>
              <button
                type="button"
                className="history-item"
                title={item.title}
                aria-current={item.conversation_id === current}
                disabled={!ready || busy}
                onClick={() => onOpen(item.conversation_id)}
              >
                <span className="history-title">{item.title}</span>
                <span className="history-time">{askedAt(item.last_asked_at)}</span>
              </button>
            </li>
          ))}
        </ul>
      </nav>

      <div className="account" ref={account} onBlur={(event) => !event.currentTarget.contains(event.relatedTarget) && setMenu(false)}>
        <div className="menu-popup" id="account-menu" hidden={!menu}>
          {email && <p className="menu-who">{email}</p>}
          <div className="menu-theme" role="group" aria-label="テーマ">
            <span aria-hidden="true">テーマ</span>
            <span className="menu-theme-options">
              {THEMES.map(({ value, name, icon }) => (
                <button key={value} type="button" className="menu-theme-option" aria-label={name} title={name} aria-pressed={theme === value} onClick={() => chooseTheme(value)}>
                  {icon()}
                </button>
              ))}
            </span>
          </div>
          <button type="button" className="menu-item" onClick={onLogout}>
            ログアウト
          </button>
        </div>
        <button ref={trigger} type="button" className="user-button" aria-expanded={menu} aria-controls="account-menu" disabled={!ready} onClick={() => setMenu(!menu)}>
          <span className="user-icon">
            <UserIcon size={14} />
          </span>
          <span className="label">{email ?? "アカウント"}</span>
        </button>
      </div>
    </aside>
  );
}
