"use client";

import { useEffect, useState } from "react";

/** 店舗で絞れる在庫の表（欠品の見込み・発注点）の、読み込みの状態 */
export type StoreDataState<T> = { kind: "loading" } | { kind: "ready"; result: T } | { kind: "problem"; message: string };

/**
 * path の API を読む。店舗を選んでいれば store_id を付ける。401 はログイン画面へ移る。
 * 読めないときは unreadable を出す。ただし 404 で API が文を返したときは、その文を出す。
 */
export function useStoreData<T>(path: string, storeId: number | undefined, unreadable: string): StoreDataState<T> {
  const [state, setState] = useState<StoreDataState<T>>({ kind: "loading" });

  useEffect(() => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    const query = storeId === undefined ? "" : `?store_id=${storeId}`;
    fetch(`${path}${query}`, { cache: "no-store", signal: controller.signal })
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
        setState({ kind: "problem", message: response.status === 404 && body?.message ? body.message : unreadable });
      })
      .catch(() => {
        if (!controller.signal.aborted) setState({ kind: "problem", message: unreadable });
      });
    return () => controller.abort();
  }, [path, storeId, unreadable]);

  return state;
}

/** 読み込み中か、読めなかったときの 1 行 */
export function StoreDataStatus({ state }: { state: Exclude<StoreDataState<unknown>, { kind: "ready" }> }) {
  if (state.kind === "loading") return <p className="text-[14px] text-muted-foreground">読み込み中…</p>;
  return <p className="text-[14px] text-body">{state.message}</p>;
}
