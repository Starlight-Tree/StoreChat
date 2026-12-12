import { Logo } from "@/components/logo";
import { LoginForm } from "./login-form";

// S-01 ログイン
export default function LoginPage() {
  return (
    <main className="auth-main">
      <div className="auth-box">
        <div className="auth-head">
          <Logo size={72} />
          <h1>StoreChat</h1>
        </div>
        <LoginForm />
      </div>
    </main>
  );
}
