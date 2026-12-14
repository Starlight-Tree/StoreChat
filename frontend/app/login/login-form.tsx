"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import type { Auth } from "@firebase/auth";
import type { WebAuthConfig } from "@/lib/auth-config";

type Sdk = { app: typeof import("@firebase/app"); auth: typeof import("@firebase/auth") };

// 手元（Auth エミュレーター）の「Google でログイン」で使う、偽の Google アカウント。エミュレーターは、署名のない ID トークンを
// 受け付ける。本番の Identity Platform は受け付けない（ADR-0029）
const LOCAL_GOOGLE_ACCOUNT = JSON.stringify({ sub: "google-local", email: "google-local@example.com", email_verified: true });

// ログインは Google か、メールアドレスとパスワード（ADR-0029）。どちらも、Identity Platform の Firebase SDK で
// ID トークンを受け取り、/api/login（画面のサーバー。中継だけ）へ送って、API（Go）に確かめてもらう。
// SDK は、ログインの状態を持たない（メモリーだけ。送ったらすぐ捨てる）。成功は / へ、失敗はこの画面にメッセージを出す。
export function LoginForm({ config, emulatorHost }: { config: WebAuthConfig; emulatorHost: string | null }) {
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const sdk = useRef<Sdk | null>(null);
  const client = useRef<Auth | null>(null); // initializeAuth は 1 つのアプリに 1 回だけ

  useEffect(() => {
    let alive = true;
    Promise.all([import("@firebase/app"), import("@firebase/auth")])
      .then(([app, auth]) => {
        if (!alive) return;
        sdk.current = { app, auth };
        setReady(true);
      })
      .catch(() => alive && setMessage("ログインの部品を読み込めませんでした。画面を開き直してください。"));
    return () => {
      alive = false;
    };
  }, []);

  // Google の画面から「戻る」で帰ると、ブラウザーが押した後の状態のまま画面を戻すことがあるので、押せるように戻す
  useEffect(() => {
    const reset = () => setBusy(false);
    window.addEventListener("pageshow", reset);
    return () => window.removeEventListener("pageshow", reset);
  }, []);

  function session(loaded: Sdk): Auth {
    const { app, auth } = loaded;
    const firebase = app.getApps().length > 0 ? app.getApp() : app.initializeApp(config);
    if (client.current) return client.current;
    client.current = auth.initializeAuth(firebase, {
      persistence: auth.inMemoryPersistence,
      popupRedirectResolver: auth.browserPopupRedirectResolver,
    });
    if (emulatorHost) auth.connectAuthEmulator(client.current, `http://${emulatorHost}`);
    return client.current;
  }

  // ID トークンを画面のサーバー（中継だけ）へ送る。成功したら / へ。失敗はメッセージを出して、押せる状態に戻す
  async function finish(idToken: string) {
    const response = await fetch("/api/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id_token: idToken }),
    });
    if (response.ok) {
      window.location.replace("/");
      return;
    }
    const body = await response.json().catch(() => null);
    setMessage(body?.message ?? "ログインできませんでした。");
    setBusy(false);
  }

  async function withGoogle() {
    const loaded = sdk.current;
    if (!loaded) return;
    setBusy(true);
    setMessage(null);
    try {
      const { auth } = loaded;
      const authClient = session(loaded);
      const provider = new auth.OAuthProvider("google.com");
      provider.addScope("openid");
      provider.addScope("email");
      // 手元は、小窓を出さずに入る。本番は小窓。ここまでに await を挟まない（小窓を、押した瞬間に開く）
      const result = emulatorHost
        ? await auth.signInWithCredential(authClient, auth.GoogleAuthProvider.credential(LOCAL_GOOGLE_ACCOUNT))
        : await auth.signInWithPopup(authClient, provider);
      const idToken = await result.user.getIdToken();
      await auth.signOut(authClient);
      await finish(idToken);
    } catch (error) {
      const code = (error as { code?: string } | null)?.code;
      setMessage(
        code === "auth/popup-closed-by-user" || code === "auth/cancelled-popup-request"
          ? "Google でのログインが取り消されました。"
          : code === "auth/popup-blocked"
            ? "ログインの小窓が、ブラウザーに止められました。許可してから、もう一度お試しください。"
            : "ログインできませんでした。",
      );
      setBusy(false);
    }
  }

  async function withPassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const loaded = sdk.current;
    if (!loaded) return;
    setBusy(true);
    setMessage(null);
    try {
      const { auth } = loaded;
      const authClient = session(loaded);
      const result = await auth.signInWithEmailAndPassword(authClient, email.trim(), password);
      const idToken = await result.user.getIdToken();
      await auth.signOut(authClient);
      await finish(idToken);
    } catch (error) {
      const code = (error as { code?: string } | null)?.code;
      setMessage(
        code === "auth/invalid-credential" ||
          code === "auth/invalid-email" ||
          code === "auth/user-not-found" ||
          code === "auth/wrong-password"
          ? "メールアドレスかパスワードが違います。"
          : code === "auth/too-many-requests"
            ? "試行が多すぎます。しばらくしてから、もう一度お試しください。"
            : "ログインできませんでした。",
      );
      setBusy(false);
    }
  }

  return (
    <>
      {message && (
        <p className="alert" role="alert">
          {message}
        </p>
      )}
      <form className="auth-form" onSubmit={withPassword}>
        <div className="field">
          <label htmlFor="email">メールアドレス</label>
          <input
            id="email"
            name="email"
            type="email"
            autoComplete="username"
            placeholder="name@example.com"
            required
            value={email}
            onChange={(event) => setEmail(event.target.value)}
          />
        </div>
        <div className="field">
          <label htmlFor="password">パスワード</label>
          <input
            id="password"
            name="password"
            type="password"
            autoComplete="current-password"
            placeholder="パスワードを入力"
            required
            value={password}
            onChange={(event) => setPassword(event.target.value)}
          />
        </div>
        <button type="submit" className="auth-submit" disabled={!ready || busy}>
          ログイン
        </button>
      </form>
      <p className="auth-or">または</p>
      <button type="button" className="google-button" onClick={withGoogle} disabled={!ready || busy}>
        <span className="google-button__logo" aria-hidden="true" />
        Google でログイン
      </button>
    </>
  );
}
