// ログイン（Identity Platform）の設定値の検査。依存を持たない（単体で試せる）。MixSim の同名のファイルと同じ形。

export type AuthEnv = Record<string, string | undefined>;

/** 画面に出す Web の設定（Firebase SDK に渡す）。apiKey は公開してよい値（Google が Web 用に発行する）。 */
export type WebAuthConfig = { apiKey: string; authDomain: string; projectId: string };

const REQUIRED = ["IDENTITY_PLATFORM_PROJECT_ID", "IDENTITY_PLATFORM_API_KEY"] as const;
/** GCP のプロジェクト ID の形（小文字・数字・ハイフン。6〜30 文字。先頭は英字、末尾はハイフンでない）。 */
const PROJECT_ID = /^[a-z][a-z0-9-]{4,28}[a-z0-9]$/;
/** ホスト名の形（ポート・パス・スキームを含まない）。 */
const HOST = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$/;

/** 問題があれば、変数名だけを含む説明を返す。問題が無ければ null。 */
export function authConfigProblem(env: AuthEnv): string | null {
  const missing = REQUIRED.filter((name) => (env[name] ?? "").trim() === "");
  if (missing.length > 0) return `missing: ${missing.join(", ")}`;
  if (!PROJECT_ID.test((env.IDENTITY_PLATFORM_PROJECT_ID ?? "").trim())) return "IDENTITY_PLATFORM_PROJECT_ID is not a project ID";
  const domain = (env.IDENTITY_PLATFORM_AUTH_DOMAIN ?? "").trim();
  if (domain !== "" && !HOST.test(domain)) return "IDENTITY_PLATFORM_AUTH_DOMAIN is not a host name";
  return null;
}

/** ブラウザーへ渡す設定。足りなければ null。authDomain の既定は `<プロジェクト ID>.firebaseapp.com`。 */
export function webAuthConfig(env: AuthEnv): WebAuthConfig | null {
  if (authConfigProblem(env) !== null) return null;
  const projectId = (env.IDENTITY_PLATFORM_PROJECT_ID ?? "").trim();
  const authDomain = (env.IDENTITY_PLATFORM_AUTH_DOMAIN ?? "").trim() || `${projectId}.firebaseapp.com`;
  return { apiKey: (env.IDENTITY_PLATFORM_API_KEY ?? "").trim(), authDomain, projectId };
}

/**
 * Auth エミュレーターのホスト（手元の開発コンテナ・CI だけ。省けば本物の Identity Platform）。
 * ブラウザーは画面のサーバーと別のホスト名でしか届かないことがある（開発コンテナのポート転送など）ので、
 * AUTH_EMULATOR_HOST_BROWSER があれば、そちらを使う（省けば FIREBASE_AUTH_EMULATOR_HOST と同じ）。
 */
export function authEmulatorHost(env: AuthEnv): string | null {
  const host = (env.AUTH_EMULATOR_HOST_BROWSER ?? env.FIREBASE_AUTH_EMULATOR_HOST ?? "").trim();
  return host === "" ? null : host;
}
