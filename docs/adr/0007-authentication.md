# ADR-0007: ログインの証明は期限つきのトークンにし、ブラウザのプログラムに渡さない

ステータス: Superseded（[ADR-0029](0029-identity-platform-login.md) で置き換え） ｜ 日付: 2026-12-10 ｜ テーマ: 認証方式 ｜ 要件: N-05、N-06、N-07

この ADR は、[ADR-0029](0029-identity-platform-login.md) で置き換えた。今は、ログインを Identity Platform にし、人を確かめるのは API だけにしている。

## 決めたこと

```mermaid
sequenceDiagram
  participant B as ブラウザ
  participant W as 画面のサーバー
  participant A as API
  B->>W: メールアドレスとパスワード
  W->>A: ログイン
  A-->>W: トークン（ログイン済みの証明）
  W-->>B: トークンを Cookie に入れる
  B->>W: 質問（Cookie が自動で付く）
  W->>A: 質問（トークンつき）
  A->>A: 本物で、期限内かを確かめる
```

- トークンには、API が署名する。API は、DB を調べなくても、本物かどうかを確かめられる。
- 期限は 8 時間。切れたら、ログインし直す。
- トークンは Cookie に入れ、ブラウザのプログラム（JavaScript）からは読めない設定にする。ほかのサイトからの要求には、付かない設定にする。
- パスワードは、元に戻せない形（ハッシュ）に変えて保存する。DB が漏れても、パスワードは分からない。
- ログインに失敗したとき、メールアドレスとパスワードのどちらが違うかは、知らせない。
- ユーザー登録の画面は作らない。ユーザーは、最初のデータと一緒に作る。

## 理由

アプリは誰でも開ける URL で公開し、質問できるのは、ログインした人だけにする。
ログインの仕組みを自分で作ることが、この課題の範囲。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 外部の認証サービスを使う | ログインを自分で作ることが、課題の範囲 |
| ログイン中の人を DB に記録し、毎回調べる | すぐ締め出せるが、要求のたびに DB を調べる。課題の前提は、トークン認証 |
| 期限を自動で延ばす | 8 時間あれば、1 日の仕事に足りる |
| パスワードのハッシュに bcrypt を使う | 安全の指針（OWASP）が、古いシステム向けとしている |
| 署名に、鍵が 2 本の方式（RS256）を使う | 発行するのも確かめるのも同じ API で、鍵は 1 本で足りる |

## 引き換え

- ログアウトしても、盗まれたトークンは、期限まで使える。
- ほかのサイトのリンクから開いた直後は、Cookie が送られず、ログイン画面になることがある。
- Next.js は、認証を専用のライブラリに任せることを勧めている。自分で作る分は、テストと人の確認で補う（ADR-0001）。
- パスワードを何度も試す攻撃への対策は、[ADR-0010](0010-publishing.md#ログインの総当たりを防ぐ) にある。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| トークン | JWT。署名は HS256。鍵は 32 バイト以上の乱数で、環境変数で渡す |
| 確かめ方 | HS256 以外の署名と、期限のないトークンは拒む |
| API への渡し方 | `Authorization: Bearer` |
| Cookie | HttpOnly・Secure・SameSite=Strict。期限はトークンと同じ |
| パスワード | Argon2id（メモリ 19 MiB、繰り返し 2、並列 1） |
| 失敗の応答 | 401。文は 1 種類だけ |

## 出典

- [OWASP: Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html)（公式。1 日使う業務アプリの期限は 4〜8 時間）
- [OWASP: Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)（公式。Argon2id の設定と、bcrypt の位置づけ）
- [OWASP: Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html)（公式。失敗の理由を知らせない）
- [RFC 8725](https://www.rfc-editor.org/rfc/rfc8725.html)（原典。受け付ける署名の方式を限る）
- [RFC 7518](https://www.rfc-editor.org/rfc/rfc7518.html) 3.2（原典。HS256 の鍵は 256 ビット以上）
- [RFC 10017](https://www.rfc-editor.org/rfc/rfc10017.html) 6.1.3.2、6.1.3.3.1（原典。Cookie の設定）
- [golang-jwt](https://pkg.go.dev/github.com/golang-jwt/jwt/v5)（公式）
- [Next.js: Authentication](https://nextjs.org/docs/app/guides/authentication)（公式）
