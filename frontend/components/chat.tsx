"use client";

import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import type { Catalog, ChatResponse, Conversation, ConversationList, ConversationSummary, GuideRequest, GuideStep } from "@/lib/api";
import { ChatRail } from "./chat-rail";
import { Composer } from "./composer";
import { ExampleRow } from "./example-row";
import { Guide } from "./guide";
import { GuideIcon } from "./icons";
import { Logo } from "./logo";
import { Result } from "./result";
import { StoreScope, TableFirst } from "./result-card";
import { Sidebar } from "./sidebar";
import { Button } from "./ui/button";
import { MAX_SAVED_STEPS, NO_TALK, type GuideTalk } from "@/lib/guide";
import { EXAMPLES, suggestNext } from "@/lib/suggestions";
import { elapsedLabel, sentAtLabel } from "@/lib/format";
import { asksForTable } from "@/lib/table";

// guide があるのは、ガイドで選んだ質問（送り直すときも、ガイドの条件で送る）。steps があるのは、ガイドの質問と選んだものを会話に出すもの（question は履歴の題で、会話には出さない）
// askedAt は、送った日時（過去の会話は、API が返す値）
// ガイドの途中でした文章の質問は、そこまでのガイドの行の下に出す。at は、前に出ていた行の数（ガイドを続けているあいだ）。
// lead は、結果が出たあとに、その質問の前に残す行。skip は、結果の steps のうち、前の質問の lead に出した数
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
};

// 自分の吹き出し
const QUESTION = "question mb-1.5 max-w-[85%] self-end rounded-lg rounded-br-[4px] bg-muted px-4 py-2 wrap-anywhere whitespace-pre-wrap";
// ガイドの質問の文は、答えと同じ見た目
const SAID = "guide-said leading-[1.85] text-body";
// 会話の区切り（左右に線）
const DIVIDER =
  "divider flex items-center gap-3 text-[12px] text-muted-foreground before:flex-1 before:border-t before:border-border before:content-[''] after:flex-1 after:border-t after:border-border after:content-['']";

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

export function Chat({ email }: { email?: string }) {
  const [ready, setReady] = useState(false);
  const [question, setQuestion] = useState("");
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [sending, setSending] = useState(false);
  const count = useRef(0);
  // 会話の番号。返事でもらい、次の質問に付ける（「どう計算した？」が、直前の結果を指すように）
  const [conversation, setConversation] = useState<string>();
  // 読めるまでは undefined（「ここに並びます」の案内を、読む前に出さないように）
  const [past, setPast] = useState<ConversationSummary[]>();
  const [openError, setOpenError] = useState<string>();
  // ガイドの選択肢。読めなくても、質問はできる
  const [catalog, setCatalog] = useState<Catalog>();
  const [guideOpen, setGuideOpen] = useState(false);
  // 空の画面で、ガイドの最初の質問を出しているとき（見出しの下に丸いボタンを並べ、入力欄は隠す）
  const [atStart, setAtStart] = useState(false);
  // ガイドの途中の行（答え済みの質問と選んだもの、今の質問）。結果が出ると、その答えの steps になる
  const [talk, setTalk] = useState<GuideTalk>(NO_TALK);
  const latest = useRef<HTMLElement>(null);
  const conversationArea = useRef<HTMLElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  // ガイドを閉じると、途中の行は消える。文章の質問の前に挟んでいた行も同じ（Guide の effect に渡すので、関数は変えない）
  const changeTalk = useCallback((next: GuideTalk) => {
    setTalk(next);
    if (next !== NO_TALK) return;
    setExchanges((list) => (list.some((item) => item.at !== undefined) ? list.map(({ at: _, ...item }) => item) : list));
  }, []);
  useEffect(() => {
    setReady(true);
    void loadPast();
    void loadCatalog();
  }, []);
  // 新しい質問と、その答えが見える位置まで送る。動きを減らす設定のときは、アニメーションなしで送る
  useEffect(() => {
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    // 戻り値は返さない。ブラウザによっては Promise が返り、React が後片付けの関数と取り違える
    latest.current?.scrollIntoView({ block: "start", behavior: calm ? "auto" : "smooth" });
  }, [exchanges]);
  // ガイドの行が増えたら、いちばん下（入力欄のすぐ上）まで送る
  useEffect(() => {
    if (talk.said.length === 0 && !talk.asking) return;
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    window.scrollTo({ top: document.documentElement.scrollHeight, behavior: calm ? "auto" : "smooth" });
  }, [talk]);

  // 過去の会話の一覧。読めなくても、質問はできる。期限切れは、質問を送ったときにログイン画面へ戻す
  async function loadPast() {
    try {
      const response = await fetch("/api/conversations");
      if (response.ok) setPast(((await response.json()) as ConversationList).conversations);
    } catch {}
  }

  async function loadCatalog() {
    try {
      const response = await fetch("/api/catalog");
      if (response.ok) setCatalog((await response.json()) as Catalog);
    } catch {}
  }

  function startNew() {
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
    // 送り直すときは同じ場所に（ガイドの行との位置も、そのまま）、新しい質問は下に足す
    const at = guide ? undefined : talk.said.length || undefined;
    const put = (exchange: Exchange) =>
      setExchanges((list) =>
        list.some((item) => item.id === id)
          ? list.map((item) => (item.id === id ? { ...exchange, at: item.at, lead: item.lead, skip: item.skip } : item))
          : [...list, exchange],
      );
    // 行との位置（at・skip）は、足すときだけ渡す。「新しい会話」のあとに遅れて届いた答えに、付け直さない
    put({ id, question: asked, askedAt, guide, steps, at, skip });
    try {
      // ガイドは、AI を呼ばずに、選んだ条件で答える（ADR-0019）
      const response = await fetch(guide ? "/api/guide" : "/api/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(guide ? { ...guide, steps: steps?.slice(-MAX_SAVED_STEPS), conversation_id: conversation } :{ question: asked, conversation_id: conversation }),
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
          ? { id, question: asked, askedAt, guide, steps, reply: body as ChatResponse }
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

  function submit() {
    const asked = question.trim();
    if (!asked || sending) return;
    setQuestion("");
    void send(asked);
  }

  async function logout() {
    await fetch("/api/logout", { method: "POST" });
    window.location.replace("/login");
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
    <div className="flex min-h-dvh">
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
      <Sidebar
        email={email}
        conversations={past}
        current={conversation}
        error={openError}
        ready={ready}
        busy={sending}
        onNew={startNew}
        onOpen={(chosen) => void open(chosen)}
        onLogout={() => void logout()}
      />
      {/* 空の画面では、見出しの位置を固定する（MixSim の開始画面と同じ高さ。入力欄が伸びても動かさない） */}
      <div className="column relative flex min-h-dvh min-w-0 flex-1 flex-col data-empty:pt-[calc(25vh+36px)]" data-empty={empty || undefined}>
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
        <main className="mx-auto flex w-full max-w-(--content-w) flex-1 flex-col gap-4.5 px-5 pt-8 pb-6 in-data-empty:flex-[0_0_auto] in-data-empty:pb-[30px]" ref={conversationArea}>
          {empty && (
            <div className="grid justify-items-center gap-4 text-center">
              <Logo size={32} />
              <h1 className="text-[26px] leading-[1.5] font-light">{atStart ? "何の数字を見ますか？" : "何を知りたいですか？"}</h1>
            </div>
          )}
          {exchanges.map((exchange, i) => (
            <Fragment key={exchange.id}>
              {!!leads[i]?.length && (
                <div className="flex flex-col gap-3">
                  <GuideLines said={leads[i]} />
                </div>
              )}
              <section className="exchange flex scroll-mt-4 flex-col gap-3" ref={i === exchanges.length - 1 ? latest : undefined}>
                {exchange.steps ? (
                  <GuideLines said={exchange.steps.slice(exchange.skip ?? 0)} />
                ) : (
                  <>
                    <SentAt iso={exchange.askedAt} />
                    <Speaker name="あなたの発言" />
                    <p className={QUESTION}>{exchange.question}</p>
                  </>
                )}
                {exchange.reply?.elapsed_ms !== undefined && (
                  <p className="elapsed -mb-0.5 flex w-fit gap-1.5 text-[13px] leading-[1.4] text-muted-foreground">
                    <span>完了</span> <span className="elapsed-time tabular-nums">{elapsedLabel(exchange.reply.elapsed_ms)}</span>
                  </p>
                )}
                {(exchange.reply || !exchange.error) && <Speaker name="StoreChat の回答" />}
                {/* 画面の読み上げは、待ちの表示と答えの文（role=status）と、失敗（role=alert）だけ。グラフや表は、対象にしない */}
                <div className="empty:hidden" role="status">
                  {exchange.reply ? (
                    <ReplyText reply={exchange.reply} />
                  ) : (
                    !exchange.error && (
                      <p className="flex items-center gap-2 text-muted-foreground">
                        {/* 待ちの回る輪（動きを減らす設定のときは、止める） */}
                        <span className="spinner size-3 flex-none animate-spinner rounded-full border-2 border-border border-t-primary motion-reduce:animate-none" aria-hidden="true" />
                        回答を作っています…
                      </p>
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
                {exchange.steps && exchange.reply?.outcome === "answered" && <p className={DIVIDER}>結果が出ました。ガイドを終了します。</p>}
              </section>
            </Fragment>
          ))}
          {(rest.length > 0 || talk.asking) && (
            <div className="flex flex-col gap-3">
              <GuideLines said={rest} asking={talk.asking} />
            </div>
          )}
        </main>
        <ChatRail conversation={conversationArea} revision={`${exchanges.map((exchange) => exchange.id).join()} ${talk.said.length}`} />
        {/* 下に固定する帯。上端は、会話の文字が溶けるように消す。空の画面では固定せず、幅は入力欄 640px（MixSim と同じ）に左右の余白を足した値 */}
        <div className="dock sticky bottom-0 z-10 mx-auto w-full max-w-(--content-w) bg-background px-5 pt-1.5 pb-2.5 before:pointer-events-none before:absolute before:inset-x-0 before:-top-7 before:bottom-0 before:-z-1 before:[background:linear-gradient(to_bottom,transparent,var(--background)_28px)] before:content-[''] in-data-empty:static in-data-empty:w-[min(42.5rem,100%)] in-data-empty:pt-0 in-data-empty:before:hidden">
          {guideOpen && catalog && <Guide catalog={catalog} busy={sending} start={empty} onFirst={setAtStart} onTalk={changeTalk} onRun={runGuide} onClose={() => setGuideOpen(false)} />}
          {!atStart && (
            <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} follow={!empty} />
          )}
          {empty && !guideOpen && (
            <p className="mt-4 flex justify-center">
              {/* ガイドの入口のボタンは、質問の例より大きい（MixSim と同じ） */}
              <Button type="button" variant="outline" size="chip" className="min-h-10.5 px-5 text-[14px]" disabled={!ready || !catalog || sending} onClick={() => setGuideOpen(true)}>
                ガイドで調べる
              </Button>
            </p>
          )}
          {empty && !guideOpen && <ExampleRow examples={EXAMPLES} disabled={!ready || sending} onPick={(example) => void send(example)} />}
          <p className="note mt-1.5 text-center text-[12px] text-muted-foreground in-data-empty:absolute in-data-empty:inset-x-0 in-data-empty:bottom-2.5">データはすべて架空のサンプルです。</p>
        </div>
      </div>
    </div>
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
          <p className={SAID}>{line.prompt}</p>
          <SentAt iso={line.answered_at} />
          <Speaker name="あなたの発言" />
          {/* 時刻のない古い記録でも、ガイドの質問と選んだものは離す */}
          <p className={`${QUESTION} [.guide-said+.sr-only+&]:mt-1.5`}>{line.answer}</p>
        </Fragment>
      ))}
      {asking && (
        <>
          <Speaker name="StoreChat の質問" />
          <p className={SAID}>{asking}</p>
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
    <time className="sent-at -mb-[3px] mt-1.5 text-center text-[12px] text-muted-foreground first:mt-0" dateTime={iso}>
      {label}
    </time>
  );
}

/** 答えの文。断りと聞き返しも、答えと同じ見た目の文で、理由だけを出す（グラフも表も出さない）。 */
function ReplyText({ reply }: { reply: ChatResponse }) {
  return <p className="answer leading-[1.85] text-body">{reply.message}</p>;
}
