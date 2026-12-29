"use client";

import { useState, type ReactNode } from "react";
import type { Error as ApiError, ExplorationReview, ReviewStatus } from "@/lib/api";
import { askedAt } from "@/lib/format";
import type { Account } from "@/lib/session";
import { PageShell } from "./app-shell";
import { ExplorationTable, SQL_BOX } from "./exploration-result";
import { Button } from "./ui/button";

type Props = Account & {
  /** 読めたときの一覧。読めなかったときは、problem に理由 */
  initial?: ExplorationReview[];
  problem?: string;
};

const TABS: { status: ReviewStatus; name: string; empty: string }[] = [
  { status: "pending", name: "まだ見ていない", empty: "まだ見ていない質問はありません。" },
  { status: "adopted", name: "採用した", empty: "採用した質問はありません。" },
  { status: "rejected", name: "使わない", empty: "使わないにした質問はありません。" },
];

const DONE: Record<ReviewStatus, string> = { pending: "まだ見ていない質問に戻しました。", adopted: "採用しました。", rejected: "使わないにしました。" };

const TAB =
  "-mb-px min-h-11 rounded-t-[6px] border-b-2 border-transparent px-3.5 text-[13px] text-muted-foreground hover:bg-tag hover:text-foreground aria-pressed:border-b-primary aria-pressed:font-bold aria-pressed:text-foreground";
const ACTION = "min-h-11 rounded-md px-5 text-[13px] font-bold disabled:opacity-60";
const PRIMARY = `${ACTION} bg-primary text-primary-foreground enabled:hover:opacity-90`;
const SECONDARY = `${ACTION} border border-input bg-card enabled:hover:bg-muted`;

/** 使った SQL。採用すると入れ替わる日付（期間の初めと終わり）に、色を付ける */
function Sql({ item }: { item: ExplorationReview }) {
  const { sql, period } = item.result;
  const dates = item.blocked_reason ? [sql] : sql.split(new RegExp(`(['"](?:${period.from}|${period.to})['"])`));
  return (
    <pre className={SQL_BOX}>
      {dates.map((part, i): ReactNode =>
        i % 2 ? (
          <mark key={i} className="rounded-[3px] bg-tag px-0.5 font-bold text-primary">
            {part}
          </mark>
        ) : (
          part
        ),
      )}
    </pre>
  );
}

type CardProps = {
  item: ExplorationReview;
  /** 送っている間は、押せないようにする */
  busy: boolean;
  error?: string;
  onReview: (review: ReviewStatus) => void;
};

function Card({ item, busy, error, onReview }: CardProps) {
  const { period } = item.result;
  return (
    <section aria-label={item.question} aria-busy={busy} className="flex flex-col gap-4 rounded-lg border border-border bg-card px-6 py-5">
      <div>
        <h2 className="text-[15.5px] font-bold wrap-anywhere text-strong">{item.question}</h2>
        <p className="text-[12px] text-muted-foreground">
          {askedAt(item.explored_at)} に調べた ・ 期間 {period.from} 〜 {period.to}
        </p>
      </div>
      <div className="grid gap-6 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-2">
          <h3 className="text-[12px] font-bold text-body">答え</h3>
          <ExplorationTable result={item.result} />
        </div>
        <div className="flex min-w-0 flex-col gap-2">
          <h3 className="text-[12px] font-bold text-body">使った SQL</h3>
          <Sql item={item} />
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-3">
        {item.review === "pending" && (
          <>
            <Button variant="ghost" size="none" type="button" className={PRIMARY} disabled={busy || item.blocked_reason !== undefined} onClick={() => onReview("adopted")}>
              採用
            </Button>
            <Button variant="ghost" size="none" type="button" className={SECONDARY} disabled={busy} onClick={() => onReview("rejected")}>
              使わない
            </Button>
          </>
        )}
        {item.review !== "pending" && (
          <Button variant="ghost" size="none" type="button" className={SECONDARY} disabled={busy} onClick={() => onReview("pending")}>
            {item.review === "adopted" ? "取り消す" : "戻す"}
          </Button>
        )}
        {error ? (
          <p role="alert" className="text-[12px] text-destructive">
            {error}
          </p>
        ) : (
          item.review !== "rejected" && (
            <p className="text-[12px] text-body">
              {item.blocked_reason ?? (item.review === "pending" ? "採用すると、色の付いた日付は、聞かれた期間に合わせて入れ替わります。" : "色の付いた日付は、聞かれた期間に合わせて入れ替わります。")}
            </p>
          )
        )}
      </div>
    </section>
  );
}

/** 調べた質問のページ（採用できる人だけ。docs/adr/0075-adopted-queries.md）。左の欄は質問の画面と同じ。だれが聞いたかは出さない */
export function Explorations({ initial, problem, ...account }: Props) {
  const [items, setItems] = useState(initial ?? []);
  const [shown, setShown] = useState<ReviewStatus>("pending");
  const [busy, setBusy] = useState<number>();
  const [failed, setFailed] = useState<{ id: number; message: string }>();
  const [done, setDone] = useState("");
  const listed = items.filter((item) => item.review === shown);

  async function review(id: number, next: ReviewStatus) {
    setBusy(id);
    setFailed(undefined);
    setDone("");
    try {
      const response = await fetch(`/api/explorations/${id}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ review: next }),
      });
      if (response.status === 401) return window.location.replace("/login");
      if (response.ok) {
        setItems((before) => before.map((item) => (item.answer_id === id ? { ...item, review: next } : item)));
        setDone(DONE[next]);
      } else {
        const { message } = (await response.json()) as ApiError;
        setFailed({ id, message });
      }
    } catch {
      setFailed({ id, message: "変えられませんでした。通信を確かめて、もう一度お試しください。" });
    } finally {
      setBusy(undefined);
    }
  }

  return (
    <PageShell {...account} page="explorations">
      <h1 className="text-[1.45rem] leading-[1.3] font-bold text-strong">調べた質問</h1>
      {problem && (
        <p role="alert" className="mt-4 text-[13px] text-body">
          {problem}
        </p>
      )}
      {initial && (
        <>
          <p className="mt-0.5 text-[12px] text-muted-foreground">
            AI が書いた SQL を確かめて、採用します。採用した質問と SQL は、90 日たっても消えません。個人の情報が無いことも確かめてください。
          </p>
          <div role="group" aria-label="見たかどうか" className="mt-3 flex gap-1 border-b border-border">
            {TABS.map(({ status, name }) => (
              <Button key={status} variant="ghost" size="none" type="button" className={TAB} aria-pressed={shown === status} onClick={() => setShown(status)}>
                {name}
                <span className="ml-2 tabular-nums">{items.filter((item) => item.review === status).length}</span>
              </Button>
            ))}
          </div>
          <p role="status" className="mt-3 min-h-[1.5em] text-[12px] text-body">
            {done}
          </p>
          <div className="mt-1 flex flex-col gap-4">
            {listed.map((item) => (
              <Card
                key={item.answer_id}
                item={item}
                busy={busy === item.answer_id}
                error={failed?.id === item.answer_id ? failed.message : undefined}
                onReview={(next) => void review(item.answer_id, next)}
              />
            ))}
            {listed.length === 0 && <p className="text-[13px] text-body">{TABS.find((item) => item.status === shown)?.empty}</p>}
          </div>
        </>
      )}
    </PageShell>
  );
}
