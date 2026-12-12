"use client";

import { useEffect, useRef, useState } from "react";
import type { ChatResponse, Conversation, ConversationList, ConversationSummary } from "@/lib/api";
import { Composer } from "./composer";
import { Logo } from "./logo";
import { Result } from "./result";
import { StoreScope, TableFirst } from "./result-card";
import { Sidebar } from "./sidebar";
import { asksForTable } from "@/lib/table";

type Exchange = { id: number; question: string; reply?: ChatResponse; error?: string };

// 空の画面に出す質問の例
const EXAMPLES = [
  "月別の店舗売上を見せて",
  "今月の時間帯別の売上は、先月と比べてどう？",
  "先月の売れ筋と死に筋の上位 10 件を教えて",
  "欠品が多い商品を教えて",
  "牛乳の、これから 4 週間の売上の予測を見せて",
];

export function Chat({ email }: { email?: string }) {
  const [ready, setReady] = useState(false);
  const [question, setQuestion] = useState("");
  const [exchanges, setExchanges] = useState<Exchange[]>([]);
  const [sending, setSending] = useState(false);
  const count = useRef(0);
  // 会話の番号。返事でもらい、次の質問に付ける（「どう計算した？」が、直前の結果を指すように）
  const [conversation, setConversation] = useState<string>();
  const [past, setPast] = useState<ConversationSummary[]>([]);
  const [openError, setOpenError] = useState<string>();
  const latest = useRef<HTMLElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    setReady(true);
    void loadPast();
  }, []);
  // 新しい質問と、その答えが見える位置まで送る。動きを減らす設定のときは、アニメーションなしで送る
  useEffect(() => {
    const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    // 戻り値は返さない。ブラウザによっては Promise が返り、React が後片付けの関数と取り違える
    latest.current?.scrollIntoView({ block: "start", behavior: calm ? "auto" : "smooth" });
  }, [exchanges]);

  // 過去の会話の一覧。読めなくても、質問はできる。期限切れは、質問を送ったときにログイン画面へ戻す
  async function loadPast() {
    try {
      const response = await fetch("/api/conversations");
      if (response.ok) setPast(((await response.json()) as ConversationList).conversations);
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

  async function send(asked: string, id = ++count.current) {
    setSending(true);
    setOpenError(undefined);
    // 送り直すときは同じ場所に、新しい質問は下に足す
    const put = (exchange: Exchange) =>
      setExchanges((list) =>
        list.some((item) => item.id === id) ? list.map((item) => (item.id === id ? exchange : item)) : [...list, exchange],
      );
    put({ id, question: asked });
    try {
      const response = await fetch("/api/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ question: asked, conversation_id: conversation }),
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
          ? { id, question: asked, reply: body as ChatResponse }
          : { id, question: asked, error: body.message ?? "エラーが起きました。" },
      );
    } catch {
      put({ id, question: asked, error: "サーバーにつながりませんでした。" });
    }
    setSending(false);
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

  const empty = exchanges.length === 0;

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
        <main className="conversation">
          {empty && (
            <div className="start">
              <Logo size={36} />
              <h1>何を調べますか？</h1>
            </div>
          )}
          {exchanges.map((exchange, i) => (
            <section key={exchange.id} className="exchange" ref={i === exchanges.length - 1 ? latest : undefined}>
              <p className="question">{exchange.question}</p>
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
                  <button type="button" className="secondary" disabled={sending} onClick={() => void send(exchange.question, exchange.id)}>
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
            </section>
          ))}
        </main>
        <div className="dock">
          <Composer value={question} onChange={setQuestion} onSubmit={submit} inputRef={input} ready={ready} sending={sending} />
          {empty && (
            <div className="examples" role="group" aria-label="質問の例">
              {EXAMPLES.map((example) => (
                <button key={example} type="button" className="chip" disabled={!ready || sending} onClick={() => void send(example)}>
                  {example}
                </button>
              ))}
            </div>
          )}
          <p className="note">データはすべて架空のサンプルです。</p>
        </div>
      </div>
    </div>
  );
}

/** 答えの文。断りと聞き返しは、理由だけを出す（グラフも表も出さない）。聞き返しは、失敗に見えない色にする。 */
function ReplyText({ reply }: { reply: ChatResponse }) {
  if (reply.outcome === "answered") return <p className="answer">{reply.message}</p>;
  const clarify = reply.outcome === "clarify";
  return (
    <div className={clarify ? "refusal refusal-clarify" : "refusal"}>
      <span className="badge">{clarify ? "確認させてください" : "答えられません"}</span>
      <p>{reply.message}</p>
    </div>
  );
}
