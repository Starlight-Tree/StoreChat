"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import type { ChatResponse, Conversation, ConversationList, ConversationSummary } from "@/lib/api";
import { History } from "./history";
import { Logo } from "./logo";
import { Result } from "./result";
import { StoreScope, TableFirst } from "./result-card";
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

export function Chat() {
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
  useEffect(() => {
    setReady(true);
    void loadPast();
  }, []);
  // 新しい質問と、その答えが見える位置まで送る
  useEffect(() => {
    // 戻り値は返さない。ブラウザによっては Promise が返り、React が後片付けの関数と取り違える
    latest.current?.scrollIntoView({ block: "start", behavior: "smooth" });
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

  function submit(event: FormEvent) {
    event.preventDefault();
    const asked = question.trim();
    if (!asked || sending) return;
    setQuestion("");
    void send(asked);
  }

  async function logout() {
    await fetch("/api/logout", { method: "POST" });
    window.location.replace("/login");
  }

  return (
    <div className="screen">
      <header className="topbar">
        <Logo size={28} />
        <span>StoreChat</span>
        <button type="button" className="secondary logout" disabled={!ready} onClick={() => void logout()}>
          ログアウト
        </button>
      </header>
      <div className="body">
        <History
          conversations={past}
          current={conversation}
          error={openError}
          disabled={!ready || sending}
          onNew={startNew}
          onOpen={(chosen) => void open(chosen)}
        />
        <div className="main">
          <main className="conversation" aria-live="polite">
            {exchanges.length === 0 && (
              <div className="empty">
                <Logo size={36} />
                <p>店舗の数字について、文章で質問できます。</p>
                <div className="examples" role="group" aria-label="質問の例">
                  {EXAMPLES.map((example) => (
                    <button key={example} type="button" className="secondary" disabled={!ready || sending} onClick={() => void send(example)}>
                      {example}
                    </button>
                  ))}
                </div>
              </div>
            )}
            {exchanges.map((exchange, i) => (
              <section key={exchange.id} className="exchange" ref={i === exchanges.length - 1 ? latest : undefined}>
                <p className="question">{exchange.question}</p>
                {exchange.reply ? (
                  <TableFirst.Provider value={asksForTable(exchange.question)}>
                    <Answer reply={exchange.reply} />
                  </TableFirst.Provider>
                ) : exchange.error ? (
                  <div className="failure">
                    <p className="error" role="alert">
                      {exchange.error}
                    </p>
                    <button type="button" className="secondary" disabled={sending} onClick={() => void send(exchange.question, exchange.id)}>
                      もう一度送る
                    </button>
                  </div>
                ) : (
                  <p className="waiting" role="status">
                    答えを作っています…
                  </p>
                )}
              </section>
            ))}
          </main>
          <form className="ask" method="post" onSubmit={submit}>
            <input
              aria-label="質問を入力"
              placeholder="質問を入力"
              maxLength={500}
              value={question}
              disabled={!ready}
              onChange={(event) => setQuestion(event.target.value)}
            />
            <button type="submit" className="primary" disabled={sending || !question.trim()}>
              送信
            </button>
          </form>
        </div>
      </div>
    </div>
  );
}

function Answer({ reply }: { reply: ChatResponse }) {
  // 断りと聞き返しは、理由だけを出す。グラフも表も出さない
  if (reply.outcome !== "answered") {
    return (
      <div className="refusal">
        <span className="badge">{reply.outcome === "clarify" ? "確認させてください" : "答えられません"}</span>
        <p>{reply.message}</p>
      </div>
    );
  }
  return (
    <>
      <p className="answer">{reply.message}</p>
      {reply.result && (
        <StoreScope.Provider value={reply.store_scope?.store_name}>
          <Result result={reply.result} />
        </StoreScope.Provider>
      )}
    </>
  );
}
