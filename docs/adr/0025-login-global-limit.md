# ADR-0025: ログインは、メールアドレスごとの上限に加えて、API 全体でも 1 分に 60 回までにする

ステータス: Accepted（理由の「パスワードの計算」は、[ADR-0029](0029-identity-platform-login.md) で古くなった） ｜ 日付: 2026-12-12 ｜ テーマ: 認証方式 ｜ 要件: N-05（Issue #45）

API 全体で 1 分に 60 回までの上限は、そのまま残る。理由にある Argon2id の計算コストは、[ADR-0029](0029-identity-platform-login.md) でパスワードの確認を Identity Platform に任せたので、もう無い。上限そのものは、Identity Platform への問い合わせが集まるのを防ぐ目的で残す。

## 決めたこと

ログインの試行は、メールアドレスに関係なく、API 全体で 1 分に 60 回までにする。超えたら、パスワードの計算をせずに、429 で断る。

- 数えるのは、成功も失敗も含めた、すべての試行。パスワードの計算の前に数える。
- メールアドレスごとの上限（1 分に失敗 10 回。[ADR-0010](0010-publishing.md)）は、[ADR-0029](0029-identity-platform-login.md) で無くなった。
- 数はメモリにだけ持つ。API の台数は 1 まで（ADR-0010）なので、全体の数になる。
- 断りの文は「ログインが集まっています。1 分ほど待ってください。」。メールアドレスごとの断りの文とは分ける。

## 理由

- パスワードの計算は、1 回で 19 MiB のメモリと CPU を使う（Argon2id）。登録のないメールアドレスでも、同じ計算をする。いまの上限は、メールアドレスごとなので、毎回違うアドレスで送られると、1 回も止まらない。
- 同時に計算するのは 4 つまで。それを超えると待つので、大量に送られると、API が詰まる。ログイン済みの利用者の質問も遅くなる（コードを読んだ結果。Issue #45 は、実行して確かめていない）。
- 1 秒に 1 回（1 分に 60 回）は、利用者が通常 1〜2 人、多くて 5 人（N-11）なら、ログインに足りる。計算の負荷は、1 コアの数 % に収まる見込み（測っていない）。
- OWASP の認証の指針は、失敗の数を、接続元の IP でなく、アカウントに付けることを求めている（多くの IP から送られても止められるように）。このアプリは、すでにそうしている。今回の穴は、アカウントが毎回違う場合なので、アカウントに付けた数だけでは止まらない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 接続元の IP ごとに数える | Cloud Run の前段が付ける接続元の値を信じる設定が要る。IP を替えられると止まらない（私の判断。調べていない） |
| CAPTCHA を付ける | OWASP は、補助の対策としている。画面と外部のサービスが増える |
| パスワードの計算を軽くする | 保存してあるパスワードの安全性が下がる（N-06） |
| メールアドレスごとの上限だけにする（今のまま） | 毎回違うアドレスで送られると、止まらない |

## 引き換え

- 攻撃されている間は、新しいログインが、全員できなくなる（429）。ログイン済みの利用者は、トークンが切れるまで（8 時間）、使い続けられる。OWASP も、上限が、ほかの利用者を締め出す攻撃に使われうると注意している。API 全体が詰まるより、ログインだけが止まるほうを選ぶ。
- 60 回は、私の仮の値。使い方が変わったら見直す。
- 台数を 2 以上にすると、数は台ごとになる。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 上限 | 全体で 1 分に 60 回。環境変数 `LOGIN_OVERALL_PER_MINUTE` で替えられる（省くと 60。1 未満・整数でない値は、起動時に断る）。本番は 60 のまま。E2E（`scripts/e2e.sh`）は、1 分に 60 回を超えてログインするので、1000 にする |
| 数え方 | 直近 1 分の試行の時刻を持つ。1 分たつと数から外れる。パスワードの計算の前に数える |
| 超えたとき | 429（`too_many_requests`）。パスワードは計算しない。メールアドレスごとの数には入れない |
| テスト | 61 回目が断られること、1 分たつと通ること、メールアドレスごとの上限は変わらないこと、断ったときにパスワードの計算をしないこと |

## 出典

- [OWASP Authentication Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)（原文: "The counter of failed logins should be associated with the account itself, rather than the source IP address"、"care must be taken to prevent it from being used to cause a denial of service by locking out other users' accounts"）
- [OWASP API Security Top 10 2023: API4](https://owasp.org/API-Security/editions/2023/en/0xa4-unrestricted-resource-consumption/)（原文: "Implement a limit on how often a client can interact with the API within a defined timeframe (rate limiting)."）
