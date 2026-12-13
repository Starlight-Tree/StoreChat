import { Logo } from "@/components/logo";
import { authEmulatorHost, webAuthConfig } from "@/lib/auth-config";
import { LoginForm } from "./login-form";

// 実行のときの環境変数を読むので、ビルド時に静的なページとして焼き込まない（焼き込むと、本番の設定を変えても反映されない）
export const dynamic = "force-dynamic";

// S-01 ログイン（ADR-0029。Google、またはメールアドレスとパスワード）
export default function LoginPage() {
  const config = webAuthConfig(process.env);
  return (
    <main className="auth-main">
      <div className="auth-box">
        <div className="auth-head">
          <Logo size={72} />
          <h1>StoreChat</h1>
        </div>
        {config ? (
          <LoginForm config={config} emulatorHost={authEmulatorHost(process.env)} />
        ) : (
          <p className="alert" role="alert">
            ログインは、まだ設定されていません。
          </p>
        )}
      </div>
      <p className="auth-footer">
        <a href="/privacy">プライバシーポリシー</a>
      </p>
    </main>
  );
}
