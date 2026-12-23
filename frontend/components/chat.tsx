"use client";

import { Fragment, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { Catalog, ChatResponse, Conversation, GuideRequest, GuideStep } from "@/lib/api";
import { A3PaperView } from "./a3-paper";
import { AppShell } from "./app-shell";
import { ChatRail } from "./chat-rail";
import { Composer, QUESTION_LIMIT } from "./composer";
import { useConversations } from "./conversations";
import { ExampleRow } from "./example-row";
import { Guide } from "./guide";
import { GuideIcon, ReportIcon } from "./icons";
import { Logo } from "./logo";
import { Result } from "./result";
import { StoreScope, TableFirst } from "./result-card";
import { SampleNote } from "./sample-note";
import { Bubble, BubbleContent } from "./ui/bubble";
import { Button } from "./ui/button";
import { Marker, MarkerContent, MarkerIcon } from "./ui/marker";
import { Message, MessageContent } from "./ui/message";
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
  useMessageScroller,
} from "./ui/message-scroller";
import { MAX_SAVED_STEPS, NO_TALK, type GuideTalk } from "@/lib/guide";
import { EXAMPLES, suggestNext } from "@/lib/suggestions";
import { elapsedLabel, sentAtLabel } from "@/lib/format";
import { asksForTable } from "@/lib/table";

// guide があるのは、ガイドで選んだ質問（送り直すときも、ガイドの条件で送る）。steps があるのは、ガイドの質問と選んだものを会話に出すもの（question は履歴の題で、会話には出さない）
// askedAt は、送った日時（過去の会話は、API が返す値）
// ガイドの途中でした文章の質問は、そこまでのガイドの行の下に出す。at は、前に出ていた行の数（ガイドを続けているあいだ）。
// lead は、結果が出たあとに、その質問の前に残す行。skip は、結果の steps のうち、前の質問の lead に出した数
// fresh は、この画面で受け取った答え（過去の会話を開いたものでない）。report は、A3 のレポートの紙を出したか、ガイドの最後の質問で断ったか
type Exchange = {
  id: number;
  question: string;
  askedAt?: string;
  reply?: ChatResponse;
  error?: string;
  guide?: GuideRequest;
  steps?: GuideStep[];
  at?: number;
  lead?: GuideStep[];
  skip?: number;
  fresh?: boolean;
  report?: "open" | "declined";
};

/** A3 のレポートにできる答え（結果があり、計算方法の説明でない） */
const reportable = (exchange: Exchange) =>
  exchange.reply?.outcome === "answered" && !!exchange.reply.result && exchange.reply.result.kind !== "calculation";

/** API に送る答えの番号: 結果のある答えを、会話の古い順に数えた番号（1 から。ADR-0059） */
const answerNumber = (exchanges: Exchange[], index: number) => exchanges.slice(0, index + 1).filter((exchange) => exchange.reply?.result).length;

// 自分の吹き出し
const QUESTION = "question border-0 rounded-lg rounded-br-[4px] px-4 py-2 text-[15px] leading-[1.7] wrap-anywhere whitespace-pre-wrap";
// 答えの文と、ガイドの質問の文は、同じ見た目（吹き出しの枠なし）
const SAID = "border-0 text-[15px] leading-[1.85] text-body";

/** 文章の質問の前に、もう出したガイドの行の数 */
const shownLines = (exchanges: Exchange[]) => exchanges.reduce((shown, exchange) => Math.max(shown, exchange.at ?? 0), 0);

/** ガイドの結果が出たとき、文章の質問の前の行を、その質問に残す */
function keepLines(exchanges: Exchange[], said: GuideStep[]): Exchange[] {
  let shown = 0;
  return exchanges.map(({ at, ...exchange }) => {
    if (at === undefined) return exchange;
    const lead = said.slice(shown, at);
    shown = at;
    return { ...exchange, lead };
  });
}

export function Chat({
  email,
  displayName,
  canRename,
  canSeeUsage,
  openId,
  draft,
}: {
  email?: string;
  displayName?: string;
  canRename?: boolean;
  canSeeUsage?: boolean;
  openId?: string;
  draft?: string;
}) {
  const [ready, setReady] = useState(false);
  // draft は、レポートの「くわしく質問する」が渡す質問文。入力欄に入れるだけで、送らない。上限を超える分は切る
  const [question, setQuestion] = useState(() => (draft ?? "").slice(0, QUESTION_LIMIT));
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [sending, setSending] = useState(false);
  const count = useRef(0);
  // 会話の番号。質問に付ける（「どう計算した？」が、直前の結果を指すように）
  const [conversation, setConversation] = useState<string>();
  // 過去の会話の一覧は、2 つの画面の上で持つ（ADR-0045）。ここでは、答えが返ったときに読み直す
  const { reload: loadPast } = useConversations();
  const [openError, setOpenError] = useState<string>();
  // ガイドの選択肢。読めなくても、質問はできる
  const [catalog, setCatalog] = useState<Catalog>();
  const [guideOpen, setGuideOpen] = useState(false);
  // 空の画面で、ガイドの最初の質問を出しているとき（見出しの下に丸いボタンを並べ、入力欄は隠す）
  const [atStart, setAtStart] = useState(false);
  // ガイドの途中の行（答え済みの質問と選んだもの、今の質問）。結果が出ると、その答えの steps になる
  const [talk, setTalk] = useState<GuideTalk>(NO_TALK);
  // 会話の欄を作り直す番号。新しい会話と、過去の会話を開いたときに変え、前の送りの状態を持ち越さない
  const [view, setView] = useState(0);
  const conversationArea = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  // ガイドを閉じると、途中の行は消える。文章の質問の前に挟んでいた行も同じ（Guide の effect に渡すので、関数は変えない）
  const changeTalk = useCallback((next: GuideTalk) => {
    setTalk(next);
    if (next !== NO_TALK) return;
    setExchanges((list) => (list.some((item) => item.at !== undefined) ? list.map(({ at: _, ...item }) => item) : list));
  }, []);
  useEffect(() => {
    setReady(true);
    void loadCatalog();
    // 集計のページの左の欄から開いた過去の会話
    if (openId) void open(openId);
    // 開くのは、最初の 1 回だけ
  }, []);
  async function loadCatalog() {
    try {
      const response = await fetch("/api/catalog");
      if (response.ok) setCatalog((await response.json()) as Catalog);
    } catch {}
  }

  function startNew() {
    setView((current) => current + 1);
    setExchanges([]);
    setConversation(undefined);
    setOpenError(undefined);
    // 下書きと、開いたガイドは、持ち越さない
    setQuestion("");
    setGuideOpen(false);
  }

  // 過去の会話を開く。AI は呼ばず、そのときの答えを出す
  async function open(chosen: string) {
    setSending(true);
    setOpenError(undefined);
    try {
      const response = await fetch(`/api/conversations/${chosen}`);
      if (response.status === 401) {
        window.location.replace("/login");
        return;
      }
      if (!response.ok) throw new Error();
      const body = (await response.json()) as Conversation;
      setView((current) => current + 1);
      setExchanges(body.exchanges.map(({ asked_at, ...exchange }) => ({ id: ++count.current, askedAt: asked_at, ...exchange })));
      setConversation(chosen);
    } catch {
      setOpenError("会話を開けませんでした。");
    }
    setSending(false);
  }

  async function send(asked: string, id = ++count.current, guide?: GuideRequest, steps?: GuideStep[], skip?: number) {
    setSending(true);
    setOpenError(undefined);
    const askedAt = new Date().toISOString();
    // 新しいセッションの番号は、最初の質問の前にここで作る。失敗して送り直しても同じ会話になり、削除で一緒に消える（ADR-0048）
    const session = conversation ?? crypto.randomUUID();
    setConversation(session);
    // 送り直すときは同じ場所に（ガイドの行との位置も、そのまま）、新しい質問は下に足す
    const at = guide ? undefined : talk.said.length || undefined;
    const put = (exchange: Exchange) =>
      setExchanges((list) =>
        list.some((item) => item.id === id)
          ? list.map((item) => (item.id === id ? { ...exchange, at: item.at, lead: item.lead, skip: item.skip } : item))
          : [...list, exchange],
      );
    // 行との位置（at・skip）は、足すときだけ渡す。「新しいセッション」のあとに遅れて届いた答えに、付け直さない
    put({ id, question: asked, askedAt, guide, steps, at, skip });
    try {
      // ガイドは、AI を呼ばずに、選んだ条件で答える（ADR-0019）
      const response = await fetch(guide ? "/api/guide" : "/api/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(guide ? { ...guide, steps: steps?.slice(-MAX_SAVED_STEPS), conversation_id: session } :{ question: asked, conversation_id: session }),
      });
      if (response.status === 401) {
        window.location.replace("/login");
        return;
      }
      const body = await response.json();
      if (response.ok) {
        setConversation((body as ChatResponse).conversation_id);
        void loadPast();
      }
      put(
        response.ok
          ? { id, question: asked, askedAt, guide, steps, reply: body as ChatResponse, fresh: true }
          : { id, question: asked, askedAt, guide, steps, error: body.message ?? "エラーが起きました。" },
      );
    } catch {
      put({ id, question: asked, askedAt, guide, steps, error: "サーバーにつながりませんでした。" });
    }
    setSending(false);
    // 続けて質問できるように、入力欄へ戻す
    input.current?.focus();
  }

  // steps があるのは、ガイドで選んだとき（会話に、質問と選んだものを出す）。次の候補からは、押した文だけ
  function runGuide(request: GuideRequest, question: string, steps?: GuideStep[]) {
    setGuideOpen(false);
    const skip = steps ? shownLines(exchanges) : 0;
    if (skip > 0) setExchanges((list) => keepLines(list, steps!));
    void send(question, undefined, request, steps, skip);
  }

  // A3 のレポートの紙を出す・ガイドの最後の質問で断る
  function setReport(id: number, report: Exchange["report"]) {
    setExchanges((list) => list.map((item) => (item.id === id ? { ...item, report } : item)));
  }

  function submit() {
    const asked = question.trim();
    if (!asked || sending) return;
    setQuestion("");
    void send(asked);
  }

  // ガイドの行が出ているあいだは、空の画面ではない
  const empty = exchanges.length === 0 && talk.said.length === 0;
  // ガイドの途中でした文章の質問の前に出す行と、そのあとに続く行
  let shown = 0;
  const leads = exchanges.map((exchange) => {
    if (exchange.at === undefined) return exchange.lead;
    const lines = talk.said.slice(shown, exchange.at);
    shown = exchange.at;
    return lines;
  });
  const rest = talk.said.slice(shown);
  // 次の質問の候補は、いちばん新しい答えにだけ出す（ADR-0020）。答えを待つ間と、失敗したあとは出さない
  const next =
    !sending && exchanges[exchanges.length - 1]?.reply && catalog
      ? suggestNext(exchanges.flatMap((exchange) => (exchange.reply ? [exchange.reply] : [])), catalog)
      : [];

  return (
    <AppShell
      lead={
        <a
          href="#question"
          className="absolute -top-16 left-2 z-3000 rounded-md bg-primary px-4 py-2.5 text-primary-foreground no-underline focus:top-2"
          onClick={(event) => {
            event.preventDefault();
            input.current?.focus();
          }}
        >
          質問の入力へ移動
        </a>
      }
      email={email}
      displayName={displayName}
      canRename={canRename}
      canSeeUsage={canSeeUsage}
      current={conversation}
      error={openError}
      ready={ready}
      busy={sending}
      onNew={startNew}
      onOpen={(chosen) => void open(chosen)}
      onDeleted={(deleted) => {
        if (deleted === conversation) startNew();
        // URL（/?c=…）に残った番号も消す。開き直したときに、消した会話を読みに行かない
        const url = new URL(window.location.href);
        if (url.searchParams.get("c") === deleted) {
          url.searchParams.delete("c");
          window.history.replaceState(null, "", url.pathname + url.search);
        }
      }}
    >
      {/* 空の画面では、見出しの位置を固定する（見出しの中心が、画面の上から約 34%。入力欄が伸びても動かさない） */}
      <div className="column relative flex min-w-0 flex-1 flex-col not-data-empty:h-dvh data-empty:min-h-dvh data-empty:pt-[calc(20vh+36px)]" data-empty={empty || undefined}>
        {/* 右上の丸いアイコン。押すと、ガイドの入・切（入っている間は色が付く）。説明は、当てるか、キーボードで移ると出る */}
        <Button
          variant="ghost"
          size="none"
          type="button"
          className="fixed top-3 right-4 z-20 grid size-9 place-items-center rounded-full border border-border bg-card p-0 text-muted-foreground enabled:hover:text-foreground disabled:opacity-50 aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-primary-foreground aria-pressed:enabled:hover:text-foreground after:pointer-events-none after:absolute after:top-[calc(100%+8px)] after:right-0 after:rounded-md after:border after:border-border after:bg-card after:px-2.5 after:py-1.5 after:text-[12px] after:leading-[18px] after:whitespace-nowrap after:text-foreground after:opacity-0 after:shadow-[0_4px_12px_var(--shadow)] after:content-[attr(data-tip)] hover:after:opacity-100 focus-visible:after:opacity-100"
          aria-label="ガイド"
          aria-pressed={guideOpen}
          aria-controls={guideOpen ? "guide" : undefined}
          disabled={!ready || !catalog || sending}
          data-tip={guideOpen ? "ガイドを終了" : "ガイドを開始"}
          onClick={() => setGuideOpen(!guideOpen)}
        >
          <GuideIcon size={18} />
        </Button>
        {/* 会話は、ページ全体ではなく、この欄の中を送る（ADR-0041） */}
        <MessageScrollerProvider key={view}>
          <main className="flex min-h-0 flex-1 flex-col in-data-empty:flex-[0_0_auto]">
            <MessageScroller>
              <MessageScrollerViewport aria-label="会話" tabIndex={empty ? -1 : 0}>
                {/* 読み上げるのは、中の status と alert だけ。欄全体を log にはしない */}
                <MessageScrollerContent
                  ref={conversationArea}
                  role="none"
                  className="mx-auto w-full max-w-(--content-w) gap-4.5 px-5 pt-8 pb-7 in-data-empty:pb-[30px]"
                >
                  {empty && (
                    <div className="grid justify-items-center gap-4 text-center">
                      <Logo size={32} />
                      <h1 className="text-[26px] leading-[1.5] font-light text-foreground/95">{atStart ? "何の数字を見ますか？" : "何を知りたいですか？"}</h1>
                    </div>
                  )}
                  {exchanges.map((exchange, i) => (
                    <Fragment key={exchange.id}>
                      {!!leads[i]?.length && (
                        <MessageScrollerItem className="flex flex-col gap-3">
                          <GuideLines said={leads[i]} />
                        </MessageScrollerItem>
                      )}
                      <MessageScrollerItem className="exchange flex flex-col gap-3" messageId={String(exchange.id)}>
                        {exchange.steps ? (
                          <GuideLines said={exchange.steps.slice(exchange.skip ?? 0)} />
                        ) : (
                          <>
                            <SentAt iso={exchange.askedAt} />
                            <Speaker name="あなたの発言" />
                            <Question>{exchange.question}</Question>
                          </>
                        )}
                        {exchange.reply?.elapsed_ms !== undefined && (
                          <Marker render={<p />} className="elapsed -mb-0.5 w-fit gap-1.5 text-[13px] leading-[1.4]">
                            <MarkerContent>完了</MarkerContent> <MarkerContent className="elapsed-time tabular-nums">{elapsedLabel(exchange.reply.elapsed_ms)}</MarkerContent>
                          </Marker>
                        )}
                        {(exchange.reply || !exchange.error) && <Speaker name="StoreChat の回答" />}
                        {/* 画面の読み上げは、待ちの表示と答えの文（role=status）と、失敗（role=alert）だけ。グラフや表は、対象にしない */}
                        <div className="empty:hidden" role="status">
                          {exchange.reply ? (
                            <Said className="answer">{exchange.reply.message}</Said>
                          ) : (
                            !exchange.error && (
                              <Marker render={<p />} className="text-[15px]">
                                {/* 待ちの回る輪（動きを減らす設定のときは、止める） */}
                                <MarkerIcon className="size-3">
                                  <span className="spinner block size-3 animate-spinner rounded-full border-2 border-border border-t-primary motion-reduce:animate-none" aria-hidden="true" />
                                </MarkerIcon>
                                <MarkerContent>回答を作っています…</MarkerContent>
                              </Marker>
                            )
                          )}
                        </div>
                        {exchange.error && !exchange.reply && (
                          <div className="flex items-center justify-between gap-3 rounded-md border border-destructive-border bg-destructive-bg px-4 py-3">
                            <p className="text-[14px] text-destructive-text" role="alert">
                              {exchange.error}
                            </p>
                            <Button type="button" variant="outline" disabled={sending} onClick={() => void send(exchange.question, exchange.id, exchange.guide, exchange.steps)}>
                              もう一度送る
                            </Button>
                          </div>
                        )}
                        {exchange.reply?.outcome === "answered" && exchange.reply.result && (
                          <TableFirst.Provider value={asksForTable(exchange.question)}>
                            <StoreScope.Provider value={exchange.reply.store_scope?.store_name}>
                              <Result result={exchange.reply.result} />
                            </StoreScope.Provider>
                          </TableFirst.Provider>
                        )}
                        {/* A3 のレポート（ADR-0059）。ガイドの結果には最後の質問を出し、ほかの答えには右下のアイコンを出す */}
                        {reportable(exchange) && exchange.steps && exchange.fresh && exchange.report === undefined ? (
                          <>
                            <Speaker name="StoreChat の質問" />
                            <Said className="report-ask">レポートにまとめますか？</Said>
                            <div className="flex flex-wrap gap-2" role="group" aria-label="レポートにまとめますか？">
                              <Button type="button" variant="outline" className="rounded-full" onClick={() => setReport(exchange.id, "open")}>
                                A3 レポートにする
                              </Button>
                              <Button type="button" variant="outline" className="rounded-full" onClick={() => setReport(exchange.id, "declined")}>
                                まとめない
                              </Button>
                            </div>
                          </>
                        ) : (
                          reportable(exchange) &&
                          exchange.report === undefined && (
                            <div className="-mt-1.5 flex justify-end">
                              <Button
                                variant="ghost"
                                size="none"
                                type="button"
                                className="relative grid size-8 place-items-center rounded-md text-muted-foreground enabled:hover:bg-muted enabled:hover:text-foreground after:pointer-events-none after:absolute after:top-[calc(100%+6px)] after:right-0 after:z-10 after:rounded-md after:border after:border-border after:bg-card after:px-2.5 after:py-1.5 after:text-[12px] after:leading-[18px] after:whitespace-nowrap after:text-foreground after:opacity-0 after:shadow-[0_4px_12px_var(--shadow)] after:content-[attr(data-tip)] hover:after:opacity-100 focus-visible:after:opacity-100"
                                aria-label="A3 レポートにする"
                                data-tip="A3 レポートにする"
                                onClick={() => setReport(exchange.id, "open")}
                              >
                                <ReportIcon size={18} />
                              </Button>
                            </div>
                          )
                        )}
                        {exchange.steps && exchange.fresh && exchange.report && (
                          <>
                            <Speaker name="あなたの発言" />
                            <Question>{exchange.report === "open" ? "A3 レポートにする" : "まとめない"}</Question>
                          </>
                        )}
                        {exchange.report === "open" && conversation && <A3PaperView conversation={conversation} answer={answerNumber(exchanges, i)} />}
                        {i === exchanges.length - 1 && next.length > 0 && (
                          <div className="flex flex-col items-start gap-0.5" role="group" aria-label="次の質問の候補">
                            {next.map((item) => (
                              // 「↳」を付けた 1 行ずつ。長い文は折り返す
                              <Button
                                key={item.label}
                                variant="ghost"
                                size="none"
                                type="button"
                                className="py-0.5 text-left text-[13.5px] text-muted-foreground before:content-['↳_'/''] enabled:hover:text-primary enabled:hover:underline disabled:opacity-60"
                                onClick={() => (item.request ? runGuide(item.request, item.label) : item.question ? void send(item.question) : setGuideOpen(true))}
                              >
                                {item.label}
                              </Button>
                            ))}
                          </div>
                        )}
                        {exchange.steps && exchange.reply?.outcome === "answered" && (
                          <Marker variant="separator" render={<p />} className="divider gap-3 text-[12px] before:mr-0 after:ml-0">
                            <MarkerContent>結果が出ました。ガイドを終了します。</MarkerContent>
                          </Marker>
                        )}
                      </MessageScrollerItem>
                    </Fragment>
                  ))}
                  {(rest.length > 0 || talk.asking) && (
                    <MessageScrollerItem className="flex flex-col gap-3">
                      <GuideLines said={rest} asking={talk.asking} />
                    </MessageScrollerItem>
                  )}
                </MessageScrollerContent>
              </MessageScrollerViewport>
              <MessageScrollerButton />
            </MessageScroller>
          </main>
          <ChatRail conversation={conversationArea} revision={`${exchanges.map((exchange) => exchange.id).join()} ${talk.said.length}`} />
          <FollowScroll exchanges={exchanges} talk={talk} />
        </MessageScrollerProvider>
        {/* 下の帯。上端は、会話の文字が溶けるように消す。空の画面では、幅は入力欄 640px（MixSim と同じ）に左右の余白を足した値 */}
        <div className="dock relative z-10 mx-auto w-full max-w-(--content-w) bg-background px-5 pt-1.5 pb-2.5 before:pointer-events-none before:absolute before:inset-x-0 before:-top-7 before:bottom-0 before:-z-1 before:[background:linear-gradient(to_bottom,transparent,var(--background)_28px)] before:content-[''] in-data-empty:static in-data-empty:w-[min(42.5rem,100%)] in-data-empty:pt-0 in-data-empty:before:hidden">
          {guideOpen && catalog && <Guide catalog={catalog} busy={sending} start={empty} onFirst={setAtStart} onTalk={changeTalk} onRun={runGuide} onClose={() => setGuideOpen(false)} />}
          {!atStart && (
            <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} follow={!empty} />
          )}
          {empty && !guideOpen && (
            <p className="mt-2 flex">
              {/* ガイドの入口は、入力欄の左下の枠のないリンク。質問の例と形を分ける。アイコンは右上と同じで、入力欄の文字の左端にそろえる */}
              <Button type="button" variant="ghost" size="none" className="ml-2.5 flex min-h-7 items-center gap-1.5 rounded-full px-2.5 text-[13px] text-muted-foreground transition-colors enabled:hover:bg-muted enabled:hover:text-foreground disabled:opacity-60 dark:text-muted-foreground/90 dark:enabled:hover:text-foreground" disabled={!ready || !catalog || sending} onClick={() => setGuideOpen(true)}>
                <GuideIcon />
                ガイドモード
              </Button>
            </p>
          )}
          {empty && !guideOpen && <ExampleRow examples={EXAMPLES} disabled={!ready || sending} onPick={(example) => void send(example)} />}
          <SampleNote className="mt-1.5 in-data-empty:absolute in-data-empty:inset-x-0 in-data-empty:bottom-2.5" />
        </div>
      </div>
    </AppShell>
  );
}

/** 会話の送り。新しい質問と答えは、欄の上に寄せる。ガイドの行が増えたら、いちばん下まで送る。 */
function FollowScroll({ exchanges, talk }: { exchanges: Exchange[]; talk: GuideTalk }) {
  const { scrollToEnd, scrollToMessage } = useMessageScroller();
  // 動きを減らす設定のときは、アニメーションなしで送る
  const behavior = (): ScrollBehavior => (window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth");
  useEffect(() => {
    const latest = exchanges[exchanges.length - 1];
    if (latest) scrollToMessage(String(latest.id), { behavior: behavior() });
  }, [exchanges, scrollToMessage]);
  useEffect(() => {
    if (talk.said.length === 0 && !talk.asking) return;
    scrollToEnd({ behavior: behavior() });
  }, [talk, scrollToEnd]);
  return null;
}

/** 自分の発言の吹き出し。 */
function Question({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <Message align="end" className={className}>
      <MessageContent>
        <Bubble align="end" variant="muted" className="mb-1.5 max-w-[85%]">
          <BubbleContent render={<p />} className={QUESTION}>
            {children}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}

/** 答えの側の文（答え・断り・聞き返し・ガイドの質問）。理由だけを出し、グラフも表も持たない。 */
function Said({ className, children }: { className: string; children: ReactNode }) {
  return (
    <Message>
      <MessageContent>
        <Bubble variant="ghost">
          <BubbleContent render={<p />} className={`${className} ${SAID}`}>
            {children}
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}

/**
 * ガイドで会話に出した行。質問の文は、答えと同じ見た目（AI の側）、選んだものは、自分の吹き出し。
 * asking は、まだ答えていない今の質問。
 */
function GuideLines({ said, asking }: { said: GuideStep[]; asking?: string }) {
  return (
    <>
      {said.map((line, index) => (
        <Fragment key={index}>
          <Speaker name="StoreChat の質問" />
          <Said className="guide-said">{line.prompt}</Said>
          <SentAt iso={line.answered_at} />
          <Speaker name="あなたの発言" />
          {/* 時刻のない古い記録でも、ガイドの質問と選んだものは離す */}
          <Question className="[[data-slot=message]+.sr-only+&]:mt-1.5">{line.answer}</Question>
        </Fragment>
      ))}
      {asking && (
        <>
          <Speaker name="StoreChat の質問" />
          <Said className="guide-said">{asking}</Said>
        </>
      )}
    </>
  );
}

/** 話した側の見出し。読み上げ用で、画面には出さない（見出しの移動で、発言を順にたどれる）。 */
function Speaker({ name }: { name: string }) {
  return <h2 className="sr-only">{name}</h2>;
}

/** 自分の発言の前の時刻。分からないとき（古い記録）は出さない。 */
function SentAt({ iso }: { iso?: string }) {
  const label = sentAtLabel(iso);
  if (!label) return null;
  return (
    <Marker render={<time dateTime={iso} />} className="sent-at -mb-[3px] mt-1.5 justify-center text-[12px] first:mt-0">
      {label}
    </Marker>
  );
}
