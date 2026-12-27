/** ログイン済みの証明（トークン）を入れる Cookie の名前。 */
export const TOKEN_COOKIE = "storechat_token";

/** 左下のアカウントのメニューに出す、ログイン中のメールアドレスを入れる Cookie の名前。表示だけに使い、認証には使わない。 */
export const EMAIL_COOKIE = "storechat_email";

/** 左下に出す表示名を入れる Cookie の名前（URL エンコードした値。docs/adr/0049-display-name.md）。表示だけに使い、認証には使わない。 */
export const NAME_COOKIE = "storechat_name";

/** ログインの入り方（google・password）を入れる Cookie の名前。表示名の「変更」を出すかの判断だけに使う。 */
export const SIGN_IN_COOKIE = "storechat_sign_in";

/** 役割（hq・manager）を入れる Cookie の名前（docs/adr/0051-role-pages.md）。メニューに「利用状況」を出すかの判断だけに使う。使えるかを決めるのは API。 */
export const ROLE_COOKIE = "storechat_role";

/** 調べた質問を採用できる人か（true・false）を入れる Cookie の名前（docs/adr/0075-adopted-queries.md）。メニューに「調べた質問」を出すかの判断だけに使う。使えるかを決めるのは API。 */
export const REVIEW_COOKIE = "storechat_can_review";

/** ログインで入れる Cookie の全部。捨てるときは、全部捨てる。 */
export const SESSION_COOKIES = [TOKEN_COOKIE, EMAIL_COOKIE, NAME_COOKIE, SIGN_IN_COOKIE, ROLE_COOKIE, REVIEW_COOKIE] as const;

/** セッションの長さ（時間）。API のセッション Cookie の期限と同じ（docs/adr/0029-identity-platform-login.md）。 */
export const SESSION_HOURS = 8;

/** ログインで入れる Cookie の付け方。 */
export function sessionCookieOptions(expires: Date) {
  return { httpOnly: true, secure: true, sameSite: "strict", path: "/", expires } as const;
}

type CookieReader = { get(name: string): { value: string } | undefined };

/** 左の欄に出す、ログイン中の人の項目。表示だけに使う。 */
export type Account = {
  /** メールアドレス。分からないとき（この版より前にログインしたとき）は出さない */
  email?: string;
  /** 左下に出す表示名（docs/adr/0049-display-name.md）。分からないときは「アカウント」 */
  displayName?: string;
  /** 表示名を変えられるか（Google で入った人だけ） */
  canRename?: boolean;
  /** メニューに「利用状況」を出すか（本部だけ。docs/adr/0051-role-pages.md） */
  canSeeUsage?: boolean;
  /** メニューに「調べた質問」を出すか（採用できる人だけ。docs/adr/0075-adopted-queries.md） */
  canReview?: boolean;
};

/** Cookie から、ログイン中の人の項目を組み立てる。 */
export function accountFrom(store: CookieReader): Account {
  return {
    email: store.get(EMAIL_COOKIE)?.value,
    displayName: displayNameFrom(store),
    canRename: canRenameFrom(store),
    canSeeUsage: canSeeUsageFrom(store),
    canReview: store.get(REVIEW_COOKIE)?.value === "true",
  };
}

/** 左下に出す表示名。Cookie が無い（この版より前にログインした）ときは、メールアドレスの @ より前。どちらも無ければ undefined。 */
function displayNameFrom(store: CookieReader): string | undefined {
  const raw = store.get(NAME_COOKIE)?.value;
  if (raw) {
    try {
      return decodeURIComponent(raw);
    } catch {
      // 読めない値は使わない
    }
  }
  return store.get(EMAIL_COOKIE)?.value.split("@")[0] || undefined;
}

/** 表示名を変えられるか。Google で入った人だけ（Cookie が無いときは、変えられない扱い）。 */
function canRenameFrom(store: CookieReader): boolean {
  return store.get(SIGN_IN_COOKIE)?.value === "google";
}

/** メニューに「利用状況」を出すか。本部だけ（Cookie が無い、この版より前にログインしたときは、出さない）。 */
function canSeeUsageFrom(store: CookieReader): boolean {
  return store.get(ROLE_COOKIE)?.value === "hq";
}
