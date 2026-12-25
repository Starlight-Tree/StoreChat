"use client";

import { useEffect, useState } from "react";

/** 在庫の数（欠品の見込み・発注点・在庫の推移）の、読み込みの状態 */
type StoreDataState<T> = { kind: "loading" } | { kind: "ready"; result: T } | { kind: "problem"; message: string };

/** 店舗で絞れる在庫の表の URL。店舗を選んでいれば store_id を付ける */
export const storeUrl = (path: string, storeId: number | undefined) => (storeId === undefined ? path : `${path}?store_id=${storeId}`);

/**
 * url の API を読む。401 はログイン画面へ移る。
 * 読めないときは unreadable を出す。ただし 404 で API が文を返したときは、その文を出す。403（ほかの店舗）の文は、showForbidden のときだけ出す。
 */
export function useStoreData<T>(url: string, unreadable: string, showForbidden = false): StoreDataState<T> {
  const [state, setState] = useState<StoreDataState<T>>({ kind: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    fetch(url, { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.status === 401) {
          window.location.replace("/login");
          return;
        }
        if (response.ok) {
          setState({ kind: "ready", result: (await response.json()) as T });
          return;
        }
        const body = (await response.json().catch(() => undefined)) as { message?: string } | undefined;
        const fromApi = (response.status === 404 || (showForbidden && response.status === 403)) && body?.message;
        setState({ kind: "problem", message: fromApi || unreadable });
      })
      .catch(() => {
        if (!controller.signal.aborted) setState({ kind: "problem", message: unreadable });
      });
    return () => controller.abort();
  }, [url, unreadable, showForbidden]);

  return state;
}

/** 読み込み中か、読めなかったときの 1 行 */
export function StoreDataStatus({ state }: { state: Exclude<StoreDataState<unknown>, { kind: "ready" }> }) {
  if (state.kind === "loading") return <p className="text-[14px] text-muted-foreground">読み込み中…</p>;
  return <p className="text-[14px] text-body">{state.message}</p>;
}
