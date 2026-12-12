"use client";

import { useEffect, useState, type FormEvent } from "react";

export function LoginForm() {
  // 画面の準備が終わる前に送信されないようにする
  const [ready, setReady] = useState(false);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => setReady(true), []);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setSending(true);
    setError("");
    try {
      const response = await fetch("/api/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: form.get("email"), password: form.get("password") }),
      });
      if (response.ok) {
        window.location.replace("/");
        return;
      }
      const body = await response.json().catch(() => null);
      setError(body?.message ?? "ログインできませんでした。");
    } catch {
      setError("サーバーにつながりませんでした。");
    }
    setSending(false);
  }

  return (
    <form className="auth-form" method="post" onSubmit={submit}>
      <div className="field">
        <label htmlFor="email">メールアドレス</label>
        <input id="email" name="email" type="email" autoComplete="username" placeholder="name@example.com" required />
      </div>
      <div className="field">
        <label htmlFor="password">パスワード</label>
        <input id="password" name="password" type="password" autoComplete="current-password" placeholder="パスワードを入力" required />
      </div>
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <button type="submit" className="auth-submit" disabled={!ready || sending}>
        ログイン
      </button>
    </form>
  );
}
