"use client";

import Link from "next/link";
import { useRef, useState } from "react";
import type { DefaultComparison, HomeMetric, Preferences, RememberedAnswer } from "@/lib/api";
import { dateLabel, metricName } from "@/lib/format";
import type { Account } from "@/lib/session";
import { PageShell } from "./app-shell";
import { FORGOTTEN, forget } from "./preference-notes";
import { HEAD } from "./table-classes";
import { Button } from "./ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "./ui/table";

type Props = Account & {
  /** 読めたときの設定。読めなかったときは、problem に理由 */
  initial?: Preferences;
  problem?: string;
  /** 追っている指標。読めなければ、名前を出さない */
  tracked?: HomeMetric[];
};

const COMPARISONS: { value: DefaultComparison; name: string; note: string }[] = [
  { value: "none", name: "比べない", note: "初めの設定" },
  { value: "previous_month", name: "前の月", note: "前月比を付ける" },
  { value: "previous_year", name: "前年の同じ月", note: "前年同月比を付ける" },
];

const FAILED = "変えられませんでした。通信を確かめて、もう一度お試しください。";

const BOX = "rounded-lg border border-border bg-card px-6 py-5 max-md:px-4";
const SECTION = `flex flex-col gap-3.5 ${BOX}`;
const TITLE = "text-[15.5px] leading-[1.5] font-bold text-strong";
const NOTE = "text-[12px] text-muted-foreground";
const LINK = "font-semibold text-primary underline underline-offset-3 hover:no-underline";

/** 自分の設定を変える求めを送る。変わらなければ false */
async function change(path: string, method: "DELETE" | "PUT", body?: object): Promise<boolean> {
  try {
    const response = await fetch(path, { method, headers: body && { "Content-Type": "application/json" }, body: body && JSON.stringify(body) });
    if (response.status === 401) window.location.replace("/login");
    return response.ok;
  } catch {
    return false;
  }
}

/** 覚えている設定のページ（docs/adr/0077-remembered-answers.md）。左の欄は質問の画面と同じ。出すのは、ログインした本人の分だけ */
export function PreferencesPage({ initial, problem, tracked, ...account }: Props) {
  const [answers, setAnswers] = useState<RememberedAnswer[]>(initial?.answers ?? []);
  const [compare, setCompare] = useState<DefaultComparison>(initial?.compare ?? "none");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState("");
  const [failed, setFailed] = useState(false);
  const title = useRef<HTMLHeadingElement>(null);
  const last = useRef<Promise<unknown>>(Promise.resolve());

  // 押した順に 1 つずつ送る。変わったかを返す
  async function run(send: () => Promise<boolean>, message: string): Promise<boolean> {
    setBusy(true);
    setDone("");
    setFailed(false);
    const sent = last.current.then(send);
    last.current = sent;
    const changed = await sent;
    if (changed) setDone(message);
    else setFailed(true);
    setBusy(false);
    return changed;
  }

  // 消えたら、一覧から除く。押したボタンも消えるので、見出しへ移る
  async function erase(send: () => Promise<boolean>, message: string, left: (list: RememberedAnswer[]) => RememberedAnswer[]) {
    if (!(await run(send, message))) return;
    setAnswers(left);
    title.current?.focus({ preventScroll: true });
  }

  // 選んだ印はすぐ替え、覚えられなければ、覚えている比べ方に戻す（続けて別のものを選んでいれば、そのまま）
  const saved = useRef(compare);
  async function choose(value: DefaultComparison) {
    setCompare(value);
    if (await run(() => change("/api/preferences/compare", "PUT", { compare: value }), "比べ方を変えました。")) saved.current = value;
    else setCompare((shown) => (shown === value ? saved.current : shown));
  }

  return (
    <PageShell {...account} page="preferences">
      <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">覚えている設定</h1>
      {problem && (
        <p role="alert" className="mt-4 text-[13px] text-body">
          {problem}
        </p>
      )}
      {initial && (
        <>
          <p className={`mt-0.5 ${NOTE}`}>あなたの質問にだけ使います。消すまで残り、会話を消しても残ります。</p>
          <div className="mt-3 min-h-[1.5em] text-[12px]">
            <p role="status" className="text-body">
              {done}
            </p>
            {failed && (
              <p role="alert" className="text-destructive-text">
                {FAILED}
              </p>
            )}
          </div>
          <div className="mt-1 flex flex-col gap-4.5">
            <section aria-labelledby="answers-title" className={SECTION}>
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h2 id="answers-title" ref={title} tabIndex={-1} className={TITLE}>
                    聞き返しへの答え
                  </h2>
                  <p className={NOTE}>次に同じことを聞いたとき、聞き返さずに答えます。消すと、また聞き返します。</p>
                </div>
                {answers.length > 0 && (
                  <Button variant="outline" type="button" className="flex-none border-input font-semibold" disabled={busy} onClick={() => void erase(() => change("/api/preferences", "DELETE"), "全部消しました。次は、また聞き返します。", () => [])}>
                    全部消す
                  </Button>
                )}
              </div>
              {answers.length === 0 ? (
                <p className="text-[13px] text-body">覚えている答えは、まだありません。</p>
              ) : (
                <Table aria-labelledby="answers-title">
                  <TableHeader>
                    <TableRow>
                      <TableHead scope="col">聞き返すこと</TableHead>
                      <TableHead scope="col">覚えている答え</TableHead>
                      <TableHead scope="col" className={HEAD}>
                        覚えた日
                      </TableHead>
                      <TableHead scope="col">
                        <span className="sr-only">消す</span>
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {answers.map((item) => (
                      <TableRow key={item.preference_id}>
                        <th scope="row" className="border-b border-border-soft px-3.5 py-2.5 text-left font-normal">
                          {item.asked}
                        </th>
                        <TableCell className="font-semibold">{item.answer}</TableCell>
                        <TableCell className={`${HEAD} text-[12px] text-muted-foreground`}>{dateLabel(item.remembered_at)}</TableCell>
                        <TableCell className="text-right">
                          <Button
                            variant="ghost"
                            size="none"
                            type="button"
                            className={`min-h-8 px-1 text-[12px] whitespace-nowrap ${LINK} disabled:opacity-60`}
                            aria-label={`${item.asked}を消す`}
                            disabled={busy}
                            onClick={() => void erase(() => forget(item.preference_id), FORGOTTEN, (list) => list.filter((one) => one !== item))}
                          >
                            消す
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </section>
            <section aria-labelledby="compare-title" className={SECTION}>
              <div>
                <h2 id="compare-title" className={TITLE}>
                  比べ方
                </h2>
                <p className={NOTE}>ひと月の売上を、比べ方を言わずに聞いたときに使います。</p>
              </div>
              <div role="radiogroup" aria-labelledby="compare-title" className="flex gap-3 max-md:flex-col">
                {COMPARISONS.map(({ value, name, note }) => (
                  <label key={value} className="flex min-h-11 flex-1 items-start gap-2.5 rounded-md border border-border px-4 py-3 has-checked:border-primary has-checked:bg-tag">
                    <input
                      type="radio"
                      name="compare"
                      value={value}
                      checked={compare === value}
                      className="mt-1 size-4 flex-none accent-primary"
                      onChange={() => void choose(value)}
                    />
                    <span className="flex flex-col">
                      <span className="text-[13px] font-semibold">{name}</span>
                      <span className="text-[12px] text-body">{note}</span>
                    </span>
                  </label>
                ))}
              </div>
            </section>
            <section aria-labelledby="tracked-title" className={`flex items-center justify-between gap-3 ${BOX}`}>
              <div>
                <h2 id="tracked-title" className={TITLE}>
                  追っている指標
                </h2>
                {tracked && <p className="text-[13px] text-body">{tracked.map((id) => metricName[id]).join("・")}</p>}
              </div>
              <Link href="/" className={`flex-none text-[12px] ${LINK}`}>
                最初の画面で変える
              </Link>
            </section>
          </div>
        </>
      )}
    </PageShell>
  );
}
