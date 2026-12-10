import { Logo } from "@/components/logo";
import { LoginForm } from "./login-form";

// S-01 ログイン
export default function LoginPage() {
  return (
    <main className="login">
      <div className="login-card">
        <div className="login-head">
          <Logo size={44} />
          <h1>StoreChat</h1>
          <p>店舗の売上を、文章で聞いて確かめられます。</p>
        </div>
        <LoginForm />
      </div>
    </main>
  );
}
