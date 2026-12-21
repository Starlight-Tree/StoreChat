/** ログイン済みの証明（トークン）を入れる Cookie の名前。 */
export const TOKEN_COOKIE = "storechat_token";

/** 左下のアカウントのメニューに出す、ログイン中のメールアドレスを入れる Cookie の名前。表示だけに使い、認証には使わない。 */
export const EMAIL_COOKIE = "storechat_email";

/** 左下に出す表示名を入れる Cookie の名前（URL エンコードした値。docs/adr/0049-display-name.md）。表示だけに使い、認証には使わない。 */
export const NAME_COOKIE = "storechat_name";

/** ログインの入り方（google・password）を入れる Cookie の名前。表示名の「変更」を出すかの判断だけに使う。 */
export const SIGN_IN_COOKIE = "storechat_sign_in";

/** ログインで入れる Cookie の全部。捨てるときは、全部捨てる。 */
export const SESSION_COOKIES = [TOKEN_COOKIE, EMAIL_COOKIE, NAME_COOKIE, SIGN_IN_COOKIE] as const;

/** セッションの長さ（時間）。API のセッション Cookie の期限と同じ（docs/adr/0029-identity-platform-login.md）。 */
export const SESSION_HOURS = 8;

/** ログインで入れる Cookie の付け方。 */
export function sessionCookieOptions(expires: Date) {
  return { httpOnly: true, secure: true, sameSite: "strict", path: "/", expires } as const;
}

type CookieReader = { get(name: string): { value: string } | undefined };

/** 左下に出す表示名。Cookie が無い（この版より前にログインした）ときは、メールアドレスの @ より前。どちらも無ければ undefined。 */
export function displayNameFrom(store: CookieReader): string | undefined {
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
export function canRenameFrom(store: CookieReader): boolean {
  return store.get(SIGN_IN_COOKIE)?.value === "google";
}
