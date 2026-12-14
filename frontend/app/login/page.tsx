import { Logo } from "@/components/logo";
import { authEmulatorHost, webAuthConfig } from "@/lib/auth-config";
import { LoginForm } from "./login-form";

// 実行のときの環境変数を読むので、ビルド時に静的なページとして焼き込まない（焼き込むと、本番の設定を変えても反映されない）
export const dynamic = "force-dynamic";

// S-01 ログイン（ADR-0029。Google、またはメールアドレスとパスワード）
export default function LoginPage() {
  const config = webAuthConfig(process.env);
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center px-4 py-6">
      <div className="w-full max-w-[380px] rounded-xl border border-border bg-card px-8 pt-10 pb-8 shadow-[0_12px_32px_var(--card-shadow)]">
        {/* ログインの大きいロゴは、灰色（MixSim などと同じ） */}
        <div className="flex flex-col items-center gap-2.5 text-center [&_svg]:text-muted-foreground">
          <Logo size={72} />
          <h1 className="text-[26px] leading-[1.3] font-bold">StoreChat</h1>
        </div>
        {config ? (
          <LoginForm config={config} emulatorHost={authEmulatorHost(process.env)} />
        ) : (
          <p className="rounded-md border border-destructive-border bg-destructive-bg px-3 py-[0.6rem] text-[13.5px] text-destructive-text" role="alert">
            ログインは、まだ設定されていません。
          </p>
        )}
      </div>
      <p className="mt-4 text-[13px] text-muted-foreground">
        <a href="/privacy" className="text-primary underline">プライバシーポリシー</a>
      </p>
    </main>
  );
}
