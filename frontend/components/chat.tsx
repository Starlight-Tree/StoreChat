"use client";

import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import type { Catalog, ChatResponse, Conversation, GuideRequest, GuideStep } from "@/lib/api";
import { AppShell } from "./app-shell";
import { ExchangeView, GuideLines } from "./chat-exchange";
import { ChatRail } from "./chat-rail";
import { Composer, QUESTION_LIMIT } from "./composer";
import { useConversations } from "./conversations";
import { ExampleRow } from "./example-row";
import { Guide } from "./guide";
import { HomeDigest, HomePanels, HomeTitle, useHomeData, useTracked } from "./home-briefing";
import { GuideIcon } from "./icons";
import { Logo } from "./logo";
import { SampleNote } from "./sample-note";
import { Button } from "./ui/button";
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
import { type Exchange, answerRef, keepLines, shownLines } from "@/lib/exchange";
import type { Account } from "@/lib/session";


export function Chat({
  openId,
  draft,
  ...account
}: Account & {
  openId?: string;
  draft?: string;
}) {
  const [ready, setReady] = useState(false);
  // draft は、レポートの「くわしく質問する」が渡す質問文。入力欄に入れるだけで、送らない。上限を超える分は切る
  const [question, setQuestion] = useState(() => (draft ?? "").slice(0, QUESTION_LIMIT));
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [sending, setSending] = useState(false);
  // 商品の候補の「ほかの商品名を入力」を押したあと（入力欄の案内を変える）
  const [naming, setNaming] = useState(false);
  // この画面で消した、覚えている設定の番号（docs/adr/0077-remembered-answers.md）。同じ設定の行は、前の答えの分も替える
  const [forgotten, setForgotten] = useState<ReadonlySet<number>>(new Set());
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

  // URL（/?c=…）に会話の番号があれば、いま開いている会話に合わせる（なければ消す）。再読み込みで、前の会話に戻らないように
  function syncUrl(opened?: string) {
    const url = new URL(window.location.href);
    if (!url.searchParams.has("c")) return;
    if (opened) url.searchParams.set("c", opened);
    else url.searchParams.delete("c");
    window.history.replaceState(null, "", url.pathname + url.search);
  }

  function startNew() {
    syncUrl();
    setView((current) => current + 1);
    setExchanges([]);
    setConversation(undefined);
    setOpenError(undefined);
    // 下書きと、開いたガイドは、持ち越さない
    setQuestion("");
    setNaming(false);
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
      setNaming(false);
      syncUrl(chosen);
    } catch {
      setOpenError("会話を開けませんでした。");
    }
    setSending(false);
  }

  async function send(asked: string, id = ++count.current, guide?: GuideRequest, steps?: GuideStep[], skip?: number) {
    setSending(true);
    setNaming(false);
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
      let reply = body as ChatResponse;
      if (response.ok && reply.can_explore && reply.answer_id) {
        put({ id, question: asked, askedAt, at, skip, exploring: true });
        reply = (await explore(session, reply.answer_id)) ?? reply;
      }
      put(
        response.ok
          ? { id, question: asked, askedAt, guide, steps, reply, fresh: true }
          : { id, question: asked, askedAt, guide, steps, error: body.message ?? "エラーが起きました。" },
      );
    } catch {
      put({ id, question: asked, askedAt, guide, steps, error: "サーバーにつながりませんでした。" });
    }
    setSending(false);
    // 続けて質問できるように、入力欄へ戻す
    input.current?.focus();
  }

  // 用意した集計で答えられない質問を、調べに出す（docs/adr/0072-bigquery-fallback.md）。調べられなければ undefined（断りのまま出す）
  async function explore(session: string, answer: number): Promise<ChatResponse | undefined> {
    try {
      const response = await fetch("/api/chat/explore", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ conversation_id: session, answer_id: answer }),
      });
      return response.ok ? ((await response.json()) as ChatResponse) : undefined;
    } catch {
      return undefined;
    }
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
  const leads = keepLines(exchanges, talk.said).map((exchange) => exchange.lead);
  const rest = talk.said.slice(shownLines(exchanges));
  // 次の質問の候補は、いちばん新しい答えにだけ出す（ADR-0020）。答えを待つ間と、失敗したあとは出さない
  const next =
    !sending && exchanges[exchanges.length - 1]?.reply && catalog
      ? suggestNext(exchanges.flatMap((exchange) => (exchange.reply ? [exchange.reply] : [])), catalog)
      : [];

  // 最初の画面のまとめ（docs/adr/0068-home-briefing.md）を出すか（空の画面で、ガイドを開いていない）。数は空の画面になるたびに読む
  const home = empty && !guideOpen;
  const homeData = useHomeData(empty);
  const [tracked, saveTracked] = useTracked(empty);
  // まとめやグラフの「なぜ？」など。その条件の質問を入力欄に入れる（送らない）
  function ask(asked: string) {
    setQuestion(asked);
    input.current?.focus();
  }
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
      {...account}
      current={conversation}
      error={openError}
      ready={ready}
      busy={sending}
      onNew={startNew}
      onOpen={(chosen) => void open(chosen)}
      onDeleted={(deleted) => {
        // 開けなかった会話の番号が URL に残っていることもある。開き直したときに、消した会話を読みに行かない
        if (deleted === conversation) startNew();
        else if (new URL(window.location.href).searchParams.get("c") === deleted) syncUrl(conversation);
      }}
    >
      {/* 空の画面では、題と入力欄を上に寄せ、その下にまとめを置く */}
      <div className={`column @container relative flex min-w-0 flex-1 flex-col not-data-empty:h-dvh data-empty:min-h-dvh ${home ? "pt-4" : "data-empty:pt-[calc(4vh+12px)]"}`} data-empty={empty || undefined}>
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
                  className={`mx-auto w-full max-w-(--content-w) gap-4.5 px-5 pt-8 pb-7 in-data-empty:pb-[30px] ${home ? "home-start" : ""}`}
                >
                  {/* 最初の画面の題は、下の帯の格子に置く。ガイドを開いたときは、ガイドの見出し */}
                  {empty && guideOpen && (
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
                        <ExchangeView
                          exchange={exchange}
                          sending={sending}
                          conversation={conversation}
                          answer={answerRef(exchanges, i)}
                          next={i === exchanges.length - 1 ? next : []}
                          choosing={!sending && i === exchanges.length - 1}
                          forgotten={forgotten}
                          onForgotten={(id) => setForgotten((before) => new Set(before).add(id))}
                          onResend={() => void send(exchange.question, exchange.id, exchange.guide, exchange.steps)}
                          onReport={(report) => setReport(exchange.id, report)}
                          onPick={(item) => (item.request ? runGuide(item.request, item.label) : item.question ? void send(item.question) : setGuideOpen(true))}
                          onChoose={(choice) => runGuide(choice.request, choice.question)}
                          onName={() => {
                            setNaming(true);
                            input.current?.focus();
                          }}
                        />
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
        {/* 下の帯。上端は、会話の文字が溶けるように消す。空の画面では、幅は入力欄 640px（MixSim と同じ）に左右の余白を足した値。
            最初の画面は、本文の欄が 880px 以上なら全幅の格子（docs/adr/0070-home-grid.md。globals.css の .home-grid） */}
        <div className={`dock relative z-10 mx-auto w-full max-w-(--content-w) bg-background px-5 pt-1.5 pb-2.5 before:pointer-events-none before:absolute before:inset-x-0 before:-top-7 before:bottom-0 before:-z-1 before:[background:linear-gradient(to_bottom,transparent,var(--background)_28px)] before:content-[''] in-data-empty:static in-data-empty:w-[min(42.5rem,100%)] in-data-empty:pt-0 in-data-empty:before:hidden ${home ? "home-dock flex flex-1 flex-col in-data-empty:pb-0" : ""}`}>
          <div className={home ? "home-grid grid gap-4 pb-3" : undefined} data-no-report={(homeData.loaded && !homeData.report) || undefined}>
          {home && <HomeTitle data={homeData} tracked={tracked} />}
          {/* 最初の画面では、まとめと質問の欄を 1 枚のカードにする。ほかの画面では、ただの入れ物 */}
          <div className={home ? "home-card @container flex min-w-0 flex-col justify-between gap-5 rounded-lg bg-card p-5" : undefined}>
          {home && <HomeDigest data={homeData} tracked={tracked} onAsk={ask} />}
          <div className="min-w-0">
          {guideOpen && catalog && <Guide catalog={catalog} busy={sending} start={empty} onFirst={setAtStart} onTalk={changeTalk} onRun={runGuide} onClose={() => setGuideOpen(false)} />}
          {!atStart && (
            <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} follow={!empty} naming={naming} />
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
          {home && <ExampleRow examples={EXAMPLES} disabled={!ready || sending} onPick={(example) => void send(example)} />}
          </div>
          </div>
          {/* 追っている指標・グラフ・要対応など。それぞれ格子の 1 区画。会話を始めると、ガイドを開いている間も、出さない */}
          {home && <HomePanels data={homeData} tracked={tracked} save={saveTracked} onAsk={ask} />}
          </div>
          {/* 最初の画面は縦に長いので、注記は、レポートと同じく、画面のいちばん下に固定する（中身は、その上を流れる） */}
          <SampleNote className={home ? "sticky bottom-0 z-10 mt-auto bg-background pt-1.5 pb-2.5" : "mt-1.5 in-data-empty:absolute in-data-empty:inset-x-0 in-data-empty:bottom-2.5"} />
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
