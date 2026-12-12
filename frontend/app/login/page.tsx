import type { Metadata } from "next";
import { Logo } from "@/components/logo";
import { LoginForm } from "./login-form";

export const metadata: Metadata = { title: "ログイン" };

// S-01 ログイン
export default function LoginPage() {
  return (
    <main className="auth-main">
      <div className="auth-box">
        <div className="auth-head">
          <Logo size={44} />
          <h1>StoreChat</h1>
          <p>店舗の売上を、文章で聞いて確かめられます。</p>
        </div>
        <LoginForm />
      </div>
    </main>
  );
}
