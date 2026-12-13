"use client";

import { Fragment, useEffect, useRef, useState } from "react";
import type { Catalog, ChatResponse, Conversation, ConversationList, ConversationSummary, GuideRequest, GuideStep } from "@/lib/api";
import { Composer } from "./composer";
import { Guide } from "./guide";
import { GuideIcon } from "./icons";
import { Logo } from "./logo";
import { Result } from "./result";
import { StoreScope, TableFirst } from "./result-card";
import { Sidebar } from "./sidebar";
import { MAX_SAVED_STEPS, NO_TALK, type GuideTalk } from "@/lib/guide";
import { suggestNext } from "@/lib/suggestions";
import { asksForTable } from "@/lib/table";

// guide があるのは、ガイドで選んだ質問（送り直すときも、ガイドの条件で送る）。steps があるのは、ガイドの質問と選んだものを会話に出すもの（question は履歴の題で、会話には出さない）
type Exchange = { id: number; question: string; reply?: ChatResponse; error?: string; guide?: GuideRequest; steps?: GuideStep[] };

// 空の画面に出す質問の例
const EXAMPLES = [
  "月別の店舗売上を見せて",
  "今月の時間帯別の売上は、先月と比べてどう？",
  "先月の売れ筋と死に筋の上位 10 件を教えて",
  "欠品が多い商品を教えて",
  "牛乳の、これから 4 週間の売上の予測を見せて",
];

export function Chat({ email, googleSignIn = false }: { email?: string; googleSignIn?: boolean }) {
  const [ready, setReady] = useState(false);
  const [question, setQuestion] = useState("");
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [sending, setSending] = useState(false);
  const count = useRef(0);
  // 会話の番号。返事でもらい、次の質問に付ける（「どう計算した？」が、直前の結果を指すように）
  const [conversation, setConversation] = useState<string>();
  const [past, setPast] = useState<ConversationSummary[]>([]);
  const [openError, setOpenError] = useState<string>();
  // ガイドの選択肢。読めなくても、質問はできる
  const [catalog, setCatalog] = useState<Catalog>();
  const [guideOpen, setGuideOpen] = useState(false);
  // 空の画面で、ガイドの最初の質問を出しているとき（見出しの下に丸いボタンを並べ、入力欄は隠す）
  const [atStart, setAtStart] = useState(false);
  // ガイドの途中の行（答え済みの質問と選んだもの、今の質問）。結果が出ると、その答えの steps になる
  const [talk, setTalk] = useState<GuideTalk>(NO_TALK);
  const latest = useRef<HTMLElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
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
      setExchanges(body.exchanges.map((exchange) => ({ id: ++count.current, ...exchange })));
      setConversation(chosen);
    } catch {
      setOpenError("会話を開けませんでした。");
    }
    setSending(false);
  }

  async function send(asked: string, id = ++count.current, guide?: GuideRequest, steps?: GuideStep[]) {
    setSending(true);
    setOpenError(undefined);
    // 送り直すときは同じ場所に、新しい質問は下に足す
    const put = (exchange: Exchange) =>
      setExchanges((list) =>
        list.some((item) => item.id === id) ? list.map((item) => (item.id === id ? exchange : item)) : [...list, exchange],
      );
    put({ id, question: asked, guide, steps });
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
          ? { id, question: asked, guide, steps, reply: body as ChatResponse }
          : { id, question: asked, guide, steps, error: body.message ?? "エラーが起きました。" },
      );
    } catch {
      put({ id, question: asked, guide, steps, error: "サーバーにつながりませんでした。" });
    }
    setSending(false);
    // 続けて質問できるように、入力欄へ戻す
    input.current?.focus();
  }

  // steps があるのは、ガイドで選んだとき（会話に、質問と選んだものを出す）。次の候補からは、押した文だけ
  function runGuide(request: GuideRequest, question: string, steps?: GuideStep[]) {
    setGuideOpen(false);
    void send(question, undefined, request, steps);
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
  // 次の質問の候補は、いちばん新しい答えにだけ出す（ADR-0020）。答えを待つ間と、失敗したあとは出さない
  const next =
    !sending && exchanges[exchanges.length - 1]?.reply && catalog
      ? suggestNext(exchanges.flatMap((exchange) => (exchange.reply ? [exchange.reply] : [])), catalog)
      : [];

  return (
    <div className="app">
      <a
        href="#question"
        className="skip-link"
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
      <div className="column" data-empty={empty || undefined}>
        <button
          type="button"
          className="mode-icon"
          aria-label="ガイド"
          aria-pressed={guideOpen}
          aria-controls={guideOpen ? "guide" : undefined}
          disabled={!ready || !catalog || sending}
          onClick={() => setGuideOpen(!guideOpen)}
        >
          <GuideIcon size={18} />
        </button>
        <main className="conversation">
          {empty && (
            <div className="start">
              <Logo size={36} />
              <h1>{atStart ? "何の数字を見ますか？" : "何を知りたいですか？"}</h1>
            </div>
          )}
          {exchanges.map((exchange, i) => (
            <section key={exchange.id} className="exchange" ref={i === exchanges.length - 1 ? latest : undefined}>
              {exchange.steps ? <GuideLines said={exchange.steps} /> : <p className="question">{exchange.question}</p>}
              {/* 画面の読み上げは、待ちの表示と答えの文（role=status）と、失敗（role=alert）だけ。グラフや表は、対象にしない */}
              <div className="reply" role="status">
                {exchange.reply ? (
                  <ReplyText reply={exchange.reply} />
                ) : (
                  !exchange.error && (
                    <p className="waiting">
                      答えを作っています<span className="ellipsis">…</span>
                    </p>
                  )
                )}
              </div>
              {exchange.error && !exchange.reply && (
                <div className="failure">
                  <p className="error" role="alert">
                    {exchange.error}
                  </p>
                  <button type="button" className="secondary" disabled={sending} onClick={() => void send(exchange.question, exchange.id, exchange.guide, exchange.steps)}>
                    もう一度送る
                  </button>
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
                <div className="suggestions" role="group" aria-label="次の質問の候補">
                  {next.map((item) => (
                    <button
                      key={item.label}
                      type="button"
                      className="follow"
                      onClick={() => (item.request ? runGuide(item.request, item.label) : setGuideOpen(true))}
                    >
                      {item.label}
                    </button>
                  ))}
                </div>
              )}
            </section>
          ))}
          {(talk.said.length > 0 || talk.asking) && (
            <div className="guide-lines">
              <GuideLines said={talk.said} asking={talk.asking} />
            </div>
          )}
        </main>
        <div className="dock">
          {guideOpen && catalog && <Guide catalog={catalog} start={empty} onFirst={setAtStart} onTalk={setTalk} onRun={runGuide} onClose={() => setGuideOpen(false)} />}
          {!atStart && (
            <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} follow={!empty} />
          )}
          {empty && !guideOpen && (
            <p className="guide-start">
              <button type="button" className="chip" disabled={!ready || !catalog || sending} onClick={() => setGuideOpen(true)}>
                ガイドで調べる
              </button>
            </p>
          )}
          {empty && !guideOpen && (
            <div className="examples" role="group" aria-label="質問の例">
              {EXAMPLES.map((example) => (
                <button key={example} type="button" className="chip" disabled={!ready || sending} onClick={() => void send(example)}>
                  {example}
                </button>
              ))}
            </div>
          )}
          <p className="note">
            データはすべて架空のサンプルです。
            {!googleSignIn && "アカウントは共用なので、入力した質問はほかの人にも見えます。"}
          </p>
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
          <p className="guide-said">{line.prompt}</p>
          <p className="question">{line.answer}</p>
        </Fragment>
      ))}
      {asking && <p className="guide-said">{asking}</p>}
    </>
  );
}

/** 答えの文。断りと聞き返しも、答えと同じ見た目の文で、理由だけを出す（グラフも表も出さない）。 */
function ReplyText({ reply }: { reply: ChatResponse }) {
  return <p className="answer">{reply.message}</p>;
}
