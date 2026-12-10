"use client";

import { useEffect, useState, type FormEvent } from "react";
import type { ChatResponse } from "@/lib/api";
import { Logo } from "./logo";
import { SalesResultView } from "./sales-result";

type Exchange = { question: string; reply?: ChatResponse; error?: string };

export function Chat() {
  const [ready, setReady] = useState(false);
  const [question, setQuestion] = useState("");
  const [exchange, setExchange] = useState<Exchange>();
  const [sending, setSending] = useState(false);
  useEffect(() => setReady(true), []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const asked = question.trim();
    if (!asked || sending) return;
    setSending(true);
    setQuestion("");
    setExchange({ question: asked });
    try {
      const response = await fetch("/api/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ question: asked }),
      });
      if (response.status === 401) {
        window.location.replace("/login");
        return;
      }
      const body = await response.json();
      setExchange(
        response.ok
          ? { question: asked, reply: body as ChatResponse }
          : { question: asked, error: body.message ?? "エラーが起きました。" },
      );
    } catch {
      setExchange({ question: asked, error: "サーバーにつながりませんでした。" });
    }
    setSending(false);
  }

  return (
    <div className="screen">
      <header className="topbar">
        <Logo size={28} />
        <span>StoreChat</span>
      </header>
      <main className="conversation" aria-live="polite">
        {exchange && (
          <>
            <p className="question">{exchange.question}</p>
            {exchange.reply && <Answer key={exchange.question} reply={exchange.reply} />}
            {exchange.error && (
              <p className="error" role="alert">
                {exchange.error}
              </p>
            )}
          </>
        )}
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
      {reply.result?.kind === "sales" && <SalesResultView result={reply.result} />}
    </>
  );
}
