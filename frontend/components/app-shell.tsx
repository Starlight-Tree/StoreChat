"use client";

import type { ComponentProps, ReactNode } from "react";
import { Sidebar } from "./sidebar";

type Props = Omit<ComponentProps<typeof Sidebar>, "onLogout"> & {
  /** 左の欄より前に置くもの（質問の画面の「質問の入力へ移動」） */
  lead?: ReactNode;
  children: ReactNode;
};

async function logout() {
  await fetch("/api/logout", { method: "POST" });
  window.location.replace("/login");
}

/** 質問の画面とレポートの共通の枠（ADR-0045）。左の欄と中身を横に並べる。左の欄に渡す状態は、各画面が決める。 */
export function AppShell({ lead, children, ...sidebar }: Props) {
  return (
    <div className="flex min-h-dvh">
      {lead}
      <Sidebar {...sidebar} onLogout={() => void logout()} />
      {children}
    </div>
  );
}
