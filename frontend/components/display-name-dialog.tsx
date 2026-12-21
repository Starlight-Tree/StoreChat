"use client";

import { Dialog } from "@base-ui/react/dialog";
import { useRouter } from "next/navigation";
import { useState, type FormEvent } from "react";
import { Button } from "./ui/button";
import { Input } from "./ui/input";

const INVALID = "1〜50 文字で入力してください。";

/** 前後の空白を除いた名前が、1〜50 文字で、制御文字がないか（API と同じ決まり。docs/adr/0049-display-name.md）。 */
function valid(name: string): boolean {
  const length = Array.from(name).length;
  return length >= 1 && length <= 50 && !/\p{Cc}/u.test(name);
}

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** いまの表示名。窓を開いたとき、入力欄に入れる */
  current: string;
};

/** 表示名を変える小窓（左下のアカウントのメニューの「変更」）。保存の返事を待つ間は、閉じられない。 */
export function DisplayNameDialog({ open, onOpenChange, current }: Props) {
  const [saving, setSaving] = useState(false);
  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!saving) onOpenChange(next);
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-50 bg-black/40" />
        <Dialog.Popup className="fixed top-1/2 left-1/2 z-50 w-[22rem] max-w-[calc(100vw-2rem)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-popover p-5 text-popover-foreground shadow-[0_8px_24px_var(--shadow)] outline-none">
          <Dialog.Title className="text-[15px] font-semibold">表示名を変更</Dialog.Title>
          <DisplayNameForm current={current} saving={saving} setSaving={setSaving} close={() => onOpenChange(false)} />
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

// 窓を閉じると外れるので、開くたびに、いまの名前から始まる
function DisplayNameForm({ current, saving, setSaving, close }: { current: string; saving: boolean; setSaving: (saving: boolean) => void; close: () => void }) {
  const router = useRouter();
  const [value, setValue] = useState(current);
  const [message, setMessage] = useState<string>();

  async function save(event: FormEvent) {
    event.preventDefault();
    const name = value.trim();
    if (!valid(name)) {
      setMessage(INVALID);
      return;
    }
    setSaving(true);
    setMessage(undefined);
    let status = 0;
    try {
      const response = await fetch("/api/display-name", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ display_name: name }),
      });
      status = response.status;
    } catch {
      // 届かなかった
    }
    setSaving(false);
    if (status === 204) {
      close();
      // 画面のサーバーが、新しい名前の Cookie を読み直す
      router.refresh();
      return;
    }
    if (status === 401) {
      window.location.replace("/login");
      return;
    }
    setMessage(
      status === 400 ? INVALID : status === 403 ? "このアカウントの表示名は、変えられません。" : "保存できませんでした。もう一度押してください。",
    );
  }

  return (
    <form onSubmit={(event) => void save(event)} noValidate>
      <label htmlFor="display-name" className="mt-3 block text-[13px] text-muted-foreground">
        表示名
      </label>
      <Input id="display-name" className="mt-1" value={value} autoComplete="off" onChange={(event) => setValue(event.target.value)} />
      {message && (
        <p role="alert" className="mt-2 text-[13px] text-destructive">
          {message}
        </p>
      )}
      <div className="mt-4 flex justify-end gap-2">
        <Dialog.Close render={<Button variant="outline" type="button" />} disabled={saving}>
          キャンセル
        </Dialog.Close>
        <Button type="submit" variant="outline" disabled={saving}>
          保存
        </Button>
      </div>
    </form>
  );
}
