"use client";

import { usePathname } from "next/navigation";
import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import type { Catalog, ChatResponse, Conversation, GuideRequest, GuideStep } from "@/lib/api";
import { usePapers } from "./a3-paper";
import { AppShell } from "./app-shell";
import { ExchangeView, GuideLines } from "./chat-exchange";
import { ChatRail } from "./chat-rail";
import { Composer, QUESTION_LIMIT } from "./composer";
import { useConversations } from "./conversations";
import { Guide } from "./guide";
import { HomeDigest, HomeTitle } from "./home-briefing";
import { useHomeData, useTracked } from "./home-data";
import { HomePanels } from "./home-panels";
import { HomeStrip } from "./home-strip";
import { CloseIcon, GuideIcon, SidePanelIcon, WidenIcon } from "./icons";
import { Logo } from "./logo";
import { InPanel, WideResults } from "./result-card";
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
import { conversationIn, conversationPath } from "@/lib/conversation-url";
import { MAX_SAVED_STEPS, NO_TALK, type GuideTalk } from "@/lib/guide";
import { suggestNext } from "@/lib/suggestions";
import { type AnswerRef, type Exchange, answerRef, keepLines, shownLines } from "@/lib/exchange";
import type { Account } from "@/lib/session";

/** 会話のパネルをホームの右に置ける画面の幅（docs/adr/0094-conversation-panel.md）。これより狭いと、会話のページへ移る */
const PANEL_ROOM = "(min-width: 1280px)";
/** パネルと帯の、枠のある小さいボタン */
const TOOL = "flex h-8 flex-none items-center gap-1.5 rounded-full border border-border bg-card px-3 text-[12.5px] font-medium text-foreground enabled:hover:bg-muted disabled:opacity-60";

export function Chat({
  draft,
  ...account
}: Account & {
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
  // URL が会話のページ（/c/<番号>）なら、その番号（docs/adr/0086-conversation-page.md）。会話を読む間に、最初の画面を出さないために使う
  const routeId = conversationIn(usePathname());
  // 画面に出している会話の番号（conversation と同じ値。URL を替えた直後にも読めるように、ref でも持つ）と、読み込み中の番号
  const shown = useRef<string>(undefined);
  const opening = useRef<string>(undefined);
  // 画面を別の会話か最初の画面に替えるたびに増やす。替える前に送った質問の答えが遅れて届いても、出さない
  const epoch = useRef(0);
  // 会話を、ホームの右のパネルに出しているか（URL は / のまま）。続きの処理でも読めるように、ref でも持つ
  const [beside, setBeside] = useState(false);
  const besideNow = useRef(false);
  // 最後にパネルに出した会話の番号。「広げる」のあとに「戻る」で / に来たとき、パネルに戻す
  const besideId = useRef<string>(undefined);
  function showBeside(on: boolean) {
    besideNow.current = on;
    if (on) besideId.current = shown.current;
    setBeside(on);
  }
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
  // A3 のレポートの紙と、対策の欄に書いた文
  const { papers, make: makePaper, write: writeMeasure } = usePapers();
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
  }, []);
  // URL が会話のページなら、その会話を出す。最初の画面なら、空に戻す。開き直したとき・「戻る」「進む」のとき・ほかのページから来たとき
  function followUrl() {
    const { pathname } = window.location;
    const id = conversationIn(pathname);
    // レポートなど、ほかのページへ移るところ
    if (!id && pathname !== "/") return;
    // 「広げる」の前後を「戻る」「進む」で行き来したとき。会話は読み直さず、出す場所だけを替える
    if (id && id === shown.current) return showBeside(false);
    if (!id && shown.current && shown.current === besideId.current && window.matchMedia(PANEL_ROOM).matches) return showBeside(true);
    if (id === shown.current || (id && id === opening.current)) return;
    if (id) void open(id, false);
    else clear();
  }
  // 見るのは、画面を開いたときと「戻る」「進む」だけ。usePathname の変化では見ない。URL を続けて替えると、Next.js が前の URL を一瞬書き戻し、
  // 別の会話へ移ったと取り違えて、出したばかりの答えを消してしまう。followUrl が読むのは URL と ref だけなので、最初の 1 つを使い続けてよい
  useEffect(() => {
    followUrl();
    window.addEventListener("popstate", followUrl);
    return () => window.removeEventListener("popstate", followUrl);
  }, []);
  async function loadCatalog() {
    try {
      const response = await fetch("/api/catalog");
      if (response.ok) setCatalog((await response.json()) as Catalog);
    } catch {}
  }

  // URL を、出している画面に合わせる。会話なら /c/<番号>、最初の画面なら /。push は履歴に足す（「戻る」で前の画面に戻れる）
  function showUrl(id: string | undefined, how: "push" | "replace" = "push") {
    const path = conversationPath(id);
    if (window.location.pathname === path) return;
    if (how === "push") window.history.pushState(null, "", path);
    else window.history.replaceState(null, "", path);
  }

  // 最初の画面の状態に戻す（URL は替えない）
  function clear() {
    epoch.current += 1;
    shown.current = undefined;
    besideId.current = undefined;
    showBeside(false);
    setSending(false);
    setView((current) => current + 1);
    setExchanges([]);
    setConversation(undefined);
    setOpenError(undefined);
    // 下書きと、開いたガイドは、持ち越さない
    setQuestion("");
    setNaming(false);
    setGuideOpen(false);
  }

  // 「広げる」: パネルの会話を、会話のページに出す（履歴に足す）
  function widen() {
    showBeside(false);
    if (shown.current) showUrl(shown.current);
  }
  // 「パネルに戻す」: 会話のページの会話を、ホームの右に出す
  function narrow() {
    showBeside(true);
    showUrl(undefined);
  }
  // ガイドの入・切。広い画面の最初の画面では、右のパネルを開いて始める。質問の前に閉じると、パネルも閉じる
  function toggleGuide(on: boolean) {
    if (!shown.current) showBeside(on && window.location.pathname === "/" && window.matchMedia(PANEL_ROOM).matches);
    setGuideOpen(on);
  }
  // パネルを置けない幅になったら、会話のページにする
  useEffect(() => {
    if (!beside) return;
    const room = window.matchMedia(PANEL_ROOM);
    const leave = () => {
      if (!room.matches) widen();
    };
    room.addEventListener("change", leave);
    return () => room.removeEventListener("change", leave);
  }, [beside]);

  // 最初の画面へ戻る。削除した会話のページは、履歴に残さない（replace）
  function startNew(how: "push" | "replace" = "push") {
    clear();
    showUrl(undefined, how);
  }

  // 過去の会話を開く。AI は呼ばず、そのときの答えを出す。左の欄から開いたときは、URL を履歴に足す。URL から開いたときは、URL はもう合っている
  async function open(chosen: string, push = true) {
    epoch.current += 1;
    const mine = epoch.current;
    opening.current = chosen;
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
      if (epoch.current !== mine) return;
      setView((current) => current + 1);
      setExchanges(body.exchanges.map(({ asked_at, ...exchange }) => ({ id: ++count.current, askedAt: asked_at, ...exchange })));
      setConversation(chosen);
      setNaming(false);
      shown.current = chosen;
      showBeside(false);
      if (push) showUrl(chosen);
    } catch {
      if (epoch.current !== mine) return;
      // URL から開けなかったときは、最初の画面に戻す（開けない番号を URL に残さない）
      if (!push) startNew("replace");
      setOpenError("会話を開けませんでした。");
    } finally {
      if (opening.current === chosen) opening.current = undefined;
    }
    if (epoch.current === mine) setSending(false);
  }

  async function send(asked: string, id = ++count.current, guide?: GuideRequest, steps?: GuideStep[], skip?: number) {
    setSending(true);
    setNaming(false);
    setOpenError(undefined);
    // パネルでガイドの最初の質問を出しているときに、選ばずに文章で聞いたら、ガイドは終える
    if (atStart) setGuideOpen(false);
    const askedAt = new Date().toISOString();
    // 新しいセッションの番号は、最初の質問の前にここで作る。失敗して送り直しても同じ会話になり、削除で一緒に消える（ADR-0048）
    const session = conversation ?? crypto.randomUUID();
    setConversation(session);
    // 最初の質問を送ったら、広い画面ではホームの右のパネルに、狭い画面では会話のページに出す（履歴に足す）
    if (shown.current !== session) {
      shown.current = session;
      if (window.location.pathname === "/" && window.matchMedia(PANEL_ROOM).matches) showBeside(true);
      else showUrl(session);
    }
    // 答えを待つ間に、ほかの画面へ移ったら、届いた答えは出さない
    const mine = epoch.current;
    const live = () => epoch.current === mine;
    // 送り直すときは同じ場所に（ガイドの行との位置も、そのまま）、新しい質問は下に足す
    const at = guide ? undefined : talk.said.length || undefined;
    const put = (exchange: Exchange) =>
      live() &&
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
        void loadPast();
        if (!live()) return;
        // API が決めた番号が違えば、URL もそれに合わせる
        const saved = (body as ChatResponse).conversation_id;
        setConversation(saved);
        if (saved !== shown.current) {
          shown.current = saved;
          if (besideNow.current) besideId.current = saved;
          else showUrl(saved, "replace");
        }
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
    if (!live()) return;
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
  function setReport(id: number, report: Exchange["report"], answer: AnswerRef) {
    // 紙は大きいので、パネルからは、広げて出す
    if (report === "open" && besideNow.current) widen();
    setExchanges((list) => list.map((item) => (item.id === id ? { ...item, report } : item)));
    if (report === "open" && conversation) void makePaper(id, conversation, answer);
  }

  function submit() {
    const asked = question.trim();
    if (!asked || sending) return;
    setQuestion("");
    void send(asked);
  }

  // ガイドの行が出ているあいだは、空の画面ではない。URL が会話のページのときも（読み込む間に、最初の画面を出さない）
  const empty = exchanges.length === 0 && talk.said.length === 0 && !routeId;
  // ガイドの途中でした文章の質問の前に出す行と、そのあとに続く行
  const leads = keepLines(exchanges, talk.said).map((exchange) => exchange.lead);
  const rest = talk.said.slice(shownLines(exchanges));
  // 次の質問の候補は、いちばん新しい答えにだけ出す（ADR-0020）。答えを待つ間と、失敗したあとは出さない
  const next =
    !sending && exchanges[exchanges.length - 1]?.reply && catalog
      ? suggestNext(exchanges.flatMap((exchange) => (exchange.reply ? [exchange.reply] : [])), catalog)
      : [];

  // 最初の画面のまとめ（docs/adr/0068-home-briefing.md）を出すか（空の画面で、ガイドを開いていない）。数は空の画面になるたびに読む
  const panel = beside && (!empty || guideOpen);
  // パネルで、ガイドの最初の質問だけを出しているとき（会話はまだ無い）
  const intro = panel && empty;
  // ホームを出しているか（空の画面か、右にパネルがあるとき）
  const start = empty || panel;
  const home = panel || (empty && !guideOpen);
  // パネルを閉じたときも、最初の画面に戻ったことになるので、読み直す（start は true のままなので、番号で見る）
  const round = start ? view : undefined;
  const homeData = useHomeData(round);
  const [tracked, saveTracked] = useTracked(round);
  // パネルを出し入れすると、押したボタンが消える。キーボードの位置を見失わないように、入力欄へ移す
  const panelBefore = useRef(panel);
  useEffect(() => {
    if (panelBefore.current === panel) return;
    panelBefore.current = panel;
    // ガイドが開いていれば、ガイドが最初の選択肢へ移す
    if (!guideOpen) input.current?.focus({ preventScroll: true });
  }, [panel]);
  // 線の無い指標のカード。その指標の質問を入力欄に入れる（送らない）
  function ask(asked: string) {
    setQuestion(asked);
    input.current?.focus();
  }
  // ガイドの入・切の丸いアイコン。入っている間は色が付く。説明は、当てるか、キーボードで移ると出る。place は、置く場所と大きさ
  const guideButton = (place: string, size = 16) => (
    <Button
      variant="ghost"
      size="none"
      type="button"
      className={`${place} grid flex-none place-items-center rounded-full border border-border bg-card p-0 text-muted-foreground enabled:hover:text-foreground disabled:opacity-50 aria-pressed:border-primary aria-pressed:bg-primary aria-pressed:text-primary-foreground aria-pressed:enabled:hover:text-foreground after:pointer-events-none after:absolute after:top-[calc(100%+8px)] after:right-0 after:rounded-md after:border after:border-border after:bg-card after:px-2.5 after:py-1.5 after:text-[12px] after:leading-[18px] after:whitespace-nowrap after:text-foreground after:opacity-0 after:shadow-[0_4px_12px_var(--shadow)] after:content-[attr(data-tip)] hover:after:opacity-100 focus-visible:after:opacity-100`}
      aria-label="選んで質問する"
      aria-pressed={guideOpen}
      aria-controls={guideOpen ? "guide" : undefined}
      disabled={!ready || !catalog || sending}
      data-tip={guideOpen ? "閉じる" : "選んで質問する"}
      onClick={() => toggleGuide(!guideOpen)}
    >
      <GuideIcon size={size} />
    </Button>
  );
  // 会話は、ページ全体ではなく、この欄の中を送る（ADR-0041）。会話のページでは本文に、パネルではその中に置く
  const Area = panel ? "div" : "main";
  const thread = (
    <InPanel.Provider value={panel}>
      <WideResults value={!empty && !panel}>
        <MessageScrollerProvider key={view}>
          <Area className="flex min-h-0 flex-1 flex-col in-data-empty:flex-[0_0_auto]">
            <MessageScroller>
              <MessageScrollerViewport aria-label="会話" tabIndex={empty ? -1 : 0}>
                {/* 読み上げるのは、中の status と alert だけ。欄全体を log にはしない */}
                <MessageScrollerContent
                  ref={conversationArea}
                  role="none"
                  className={`mx-auto w-full gap-4.5 px-5 ${panel ? "pt-6 pb-5" : "pt-8 pb-7"} in-data-empty:pb-[30px] ${empty ? "max-w-(--content-w)" : "thread-w thread-enter"} ${home ? "home-start" : ""}`}
                >
                  {/* 最初の画面の題は、下の帯の格子に置く。ガイドを開いたときは、ガイドの見出し */}
                  {empty && guideOpen && (
                    <div className="grid justify-items-center gap-4 text-center">
                      <Logo size={32} />
                      <h1 className="text-[24px] leading-[1.5] font-light text-foreground/95">{atStart ? "何の数字を見ますか？" : "何を知りたいですか？"}</h1>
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
                          paper={papers[exchange.id]}
                          next={i === exchanges.length - 1 ? next : []}
                          choosing={!sending && i === exchanges.length - 1}
                          forgotten={forgotten}
                          onForgotten={(id) => setForgotten((before) => new Set(before).add(id))}
                          onResend={() => void send(exchange.question, exchange.id, exchange.guide, exchange.steps)}
                          onReport={(report) => setReport(exchange.id, report, answerRef(exchanges, i))}
                          onMeasure={(key, value) => writeMeasure(exchange.id, key, value)}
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
          </Area>
          {!panel && <ChatRail conversation={conversationArea} revision={`${exchanges.map((exchange) => exchange.id).join()} ${talk.said.length}`} />}
          <FollowScroll exchanges={exchanges} talk={talk} />
        </MessageScrollerProvider>
      </WideResults>
    </InPanel.Provider>
  );
  // ガイドと質問の入力欄。最初の画面と会話のページでは下の帯に、パネルではその下に置く
  const entry = (
    <>
      {guideOpen && catalog && <Guide catalog={catalog} busy={sending} start={empty} onFirst={setAtStart} onTalk={changeTalk} onRun={runGuide} onClose={() => toggleGuide(false)} />}
      {(!atStart || intro) && (
        <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} follow={!empty} naming={naming} />
      )}
    </>
  );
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
      page={start ? "home" : "chat"}
      current={conversation}
      error={openError}
      ready={ready}
      busy={sending}
      onNew={() => startNew()}
      onOpen={(chosen) => void open(chosen)}
      onDeleted={(deleted) => {
        // 消した会話のページは、履歴に残さない（「戻る」で、消した会話を読みに行かない）
        if (deleted === conversation) startNew("replace");
      }}
    >
      {/* 空の画面では、題と入力欄を上に寄せ、その下にまとめを置く。右にパネルがあるときは、入力欄だけがパネルへ移る */}
      <div className={`column @container relative flex min-w-0 flex-1 flex-col not-data-empty:h-dvh data-empty:min-h-dvh ${home ? "pt-4" : "data-empty:pt-[calc(4vh+12px)]"}`} data-empty={start || undefined} role={panel ? "main" : undefined}>
        {empty && !panel && guideButton("fixed top-3 right-4 z-20 size-9", 18)}
        {/* 会話のページの上の帯。最初の画面へ戻れ、最初の画面の数も見える（docs/adr/0086-conversation-page.md） */}
        {!start && (
          <HomeStrip data={homeData} tracked={tracked} disabled={!ready || sending} onHome={() => startNew()}>
            {guideButton("relative z-20 size-7")}
            {exchanges.length > 0 && (
              <Button type="button" variant="outline" size="none" className={`${TOOL} h-7 max-[1280px]:hidden`} disabled={sending} onClick={narrow}>
                <SidePanelIcon size={15} />
                パネルに戻す
              </Button>
            )}
          </HomeStrip>
        )}
        {!panel && thread}
        {/* 下の帯。上端は、会話の文字が溶けるように消す。空の画面では、幅は入力欄 640px（MixSim と同じ）に左右の余白を足した値。
            最初の画面は、本文の欄が 880px 以上なら全幅の格子（docs/adr/0070-home-grid.md。globals.css の .home-grid） */}
        <div className={`dock relative z-10 mx-auto w-full ${start ? "max-w-(--content-w)" : "thread-w"} bg-background px-5 pt-1.5 pb-2.5 before:pointer-events-none before:absolute before:inset-x-0 before:-top-7 before:bottom-0 before:-z-1 before:[background:linear-gradient(to_bottom,transparent,var(--background)_28px)] before:content-[''] in-data-empty:static in-data-empty:w-[min(calc(640px+2.5rem),100%)] in-data-empty:pt-0 in-data-empty:before:hidden ${home ? "home-dock flex flex-1 flex-col in-data-empty:pb-0" : ""}`}>
          <div className={home ? "home-grid grid gap-4 pb-3" : undefined} data-no-report={(homeData.loaded && !homeData.report) || undefined}>
          {home && <HomeTitle data={homeData} />}
          {/* 最初の画面では、まとめと質問の欄を 1 枚のカードにする。ほかの画面では、ただの入れ物。
              欠品リスクを出していない人は、まとめが短いので、質問の欄を下の端に置かず、まとめのすぐ下に続ける */}
          <div className={home ? `home-card @container flex min-w-0 flex-col ${tracked && !tracked.includes("risk") ? "" : "justify-between"} gap-5 rounded-lg bg-card p-5` : undefined}>
          {home && <HomeDigest data={homeData} tracked={tracked} disabled={!ready || sending} asking={panel ? (exchanges[exchanges.length - 1]?.question ?? "") : undefined} onSend={(asked) => void send(asked)} />}
          {!panel && <div className="min-w-0">{entry}</div>}
          </div>
          {/* 追っている指標・グラフ・要対応など。それぞれ格子の 1 区画。会話を始めると、ガイドを開いている間も、出さない */}
          {home && <HomePanels data={homeData} tracked={tracked} save={saveTracked} disabled={!ready || sending} onAsk={ask} onSend={(asked) => void send(asked)} />}
          </div>
          {/* 最初の画面は縦に長いので、注記は、レポートと同じく、画面のいちばん下に固定する（中身は、その上を流れる） */}
          <SampleNote className={home ? "sticky bottom-0 z-10 mt-auto bg-background pt-1.5 pb-2.5 shadow-[0_1px_0_var(--background)]" : "mt-1.5 in-data-empty:absolute in-data-empty:inset-x-0 in-data-empty:bottom-2.5"} />
        </div>
      </div>
      {/* ホームの右の、会話のパネル（docs/adr/0094-conversation-panel.md）。ホームはページごと送り、パネルは画面に留める */}
      {panel && (
        <aside aria-labelledby="panel-title" data-panel className="conversation-panel sticky top-0 z-15 flex h-dvh w-[440px] flex-none flex-col self-start border-l border-border bg-background">
          <div className="flex h-13 flex-none items-center gap-2 border-b border-border-soft pr-3.5 pl-5">
            <h2 id="panel-title" className="mr-auto text-[14px] font-semibold text-strong">
              会話
            </h2>
            {/* 選んでいる間は出さない。閉じるのは、右の × と Escape */}
            {!guideOpen && guideButton("relative z-20 size-8")}
            {exchanges.length > 0 && (
              <Button type="button" variant="outline" size="none" className={TOOL} onClick={widen}>
                <WidenIcon size={15} />
                広げる
              </Button>
            )}
            <Button type="button" variant="outline" size="none" className="grid size-8 flex-none place-items-center rounded-full text-muted-foreground enabled:hover:text-foreground" aria-label="パネルを閉じる" title="閉じる" onClick={() => startNew()}>
              <CloseIcon size={15} />
            </Button>
          </div>
          {!intro && thread}
          {/* ガイドの最初の質問は、上に見出しと選択肢、下に入力欄。1 つ選ぶと、会話と、入力欄の上の選択肢に替わる */}
          <div className={`relative z-10 bg-background px-3.5 pb-3.5 ${intro ? "flex min-h-0 flex-1 flex-col overflow-y-auto pt-14 [&>.composer]:mt-auto" : "flex-none pt-1.5"}`}>
            {intro && (
              <div className="mb-5 grid justify-items-center gap-3 text-center">
                <Logo size={28} />
                <h3 className="text-[19px] leading-[1.5] font-light text-foreground/95">何の数字を見ますか？</h3>
              </div>
            )}
            {entry}
          </div>
        </aside>
      )}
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
