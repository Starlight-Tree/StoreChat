"use client";

import { AlertDialog } from "@base-ui/react/alert-dialog";
import { useState } from "react";
import { MoreIcon } from "./icons";
import { Button } from "./ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

type Props = {
  /** 会話の題 */
  title: string;
  disabled: boolean;
  /** 削除する。できたら true */
  onDelete: () => Promise<boolean>;
};

/** 過去の会話の行の「…」。削除は、確認の窓を挟む（docs/adr/0048-delete-conversation.md）。 */
export function SessionMenu({ title, disabled, onDelete }: Props) {
  const [menu, setMenu] = useState(false);
  const [asking, setAsking] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [failed, setFailed] = useState(false);

  async function confirm() {
    setDeleting(true);
    setFailed(false);
    // できたときは、行ごと消えるので、窓も閉じる
    if (!(await onDelete())) {
      setFailed(true);
      setDeleting(false);
    }
  }

  return (
    <>
      <Popover open={menu} onOpenChange={setMenu}>
        <PopoverTrigger
          render={<Button variant="ghost" size="none" />}
          className="absolute top-1/2 right-1 grid size-[24px] -translate-y-1/2 place-items-center rounded-md p-0 text-muted-foreground opacity-0 group-focus-within:opacity-100 group-hover:opacity-100 aria-expanded:opacity-100 enabled:hover:bg-card enabled:hover:text-foreground"
          aria-label={`「${title}」の操作`}
          disabled={disabled}
        >
          <MoreIcon />
        </PopoverTrigger>
        <PopoverContent aria-label="セッションの操作" side="right" align="start" className="w-32 p-1">
          <Button
            variant="ghost"
            size="none"
            type="button"
            className="flex h-8 w-full items-center rounded-md px-2 text-[13px] text-destructive hover:bg-muted"
            onClick={() => {
              setMenu(false);
              setFailed(false);
              setDeleting(false);
              setAsking(true);
            }}
          >
            削除
          </Button>
        </PopoverContent>
      </Popover>
      {/* 返事を待つ間は閉じられない。閉じても削除は取り消せないので、取り消せたように見せない */}
      <AlertDialog.Root
        open={asking}
        onOpenChange={(open) => {
          if (!deleting) setAsking(open);
        }}
      >
        <AlertDialog.Portal>
          <AlertDialog.Backdrop className="fixed inset-0 z-50 bg-black/40" />
          <AlertDialog.Popup className="fixed top-1/2 left-1/2 z-50 w-[22rem] max-w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-popover p-5 text-popover-foreground shadow-[0_8px_24px_var(--shadow)] outline-none">
            <AlertDialog.Title className="text-[14px] font-semibold">このセッションを削除しますか？</AlertDialog.Title>
            <AlertDialog.Description className="mt-2 text-[12px] leading-[1.6] wrap-anywhere text-muted-foreground">
              「{title}」を削除します。元に戻せません。
            </AlertDialog.Description>
            {failed && (
              <p role="alert" className="mt-2 text-[12px] text-destructive">
                削除できませんでした。もう一度押してください。
              </p>
            )}
            <div className="mt-4 flex justify-end gap-2">
              <AlertDialog.Close render={<Button variant="outline" />} disabled={deleting}>
                キャンセル
              </AlertDialog.Close>
              <Button type="button" variant="outline" className="border-destructive text-destructive" disabled={deleting} onClick={() => void confirm()}>
                削除する
              </Button>
            </div>
          </AlertDialog.Popup>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </>
  );
}
