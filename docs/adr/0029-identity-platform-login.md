# ADR-0029: ログインを Identity Platform（Google と、デモ用のメール・パスワード）にし、人を確かめるのは API だけにする

ステータス: Accepted（Google でログインできる人は、[ADR-0030](0030-open-google-login.md) で、テスト用のエミュレーターの置き方は、[ADR-0085](0085-test-services-per-run.md) で置き換え） ｜ 日付: 2026-12-13（2026-12-14 に、手元のログインとテスト用のエミュレーターを、2026-12-25 に、公開しているアカウントの守りを追記） ｜ テーマ: 認証方式 ｜ 要件: N-05〜N-07

[ADR-0007](0007-authentication.md) と、[ADR-0025](0025-login-global-limit.md) の一部（メールアドレスごとの上限・パスワードの計算）を置き換える。

## 決めたこと

ログインを Identity Platform（Google の認証サービス。Firebase Authentication と同じ仕組み）にする。入り方は 2 つ。

- Google でログイン（許可した Google アカウント）
- メールアドレスとパスワード（README のテストアカウント 2 つ）

```mermaid
sequenceDiagram
  participant B as ブラウザ
  participant G as Identity Platform
  participant W as 画面のサーバー
  participant A as API
  B->>G: Google またはメールとパスワードでログイン
  G-->>B: ID トークン（1 時間）
  B->>W: ID トークン
  W->>A: ログイン（ID トークン）
  A->>A: 確かめる。users で許可を調べる
  A->>G: セッション Cookie を作る
  A-->>W: セッション Cookie の値（8 時間）
  W-->>B: Cookie に入れる
  B->>W: 質問（Cookie が自動で付く）
  W->>A: 質問（Cookie の値つき）
  A->>A: Google の公開鍵で確かめる
```

- **人を確かめるのは API だけ。** 画面のサーバーは、中継するだけ（[ADR-0002](0002-architecture.md)）。
- ログインのとき、API は、ID トークンの署名・発行元・対象・期限と、ログインの方法・メールの確認・5 分以内のログインかを確かめる。
- 質問のたびに、API は、Cookie の値を Google の公開鍵で確かめる。API は、署名の秘密の鍵を持たない。
- 通すのは、`users` に行がある人だけ。**入り方（`google` か `password`）が行と違えば、通さない。** メール・パスワードのアカウントは、API キーを知っていればだれでも作れるので、Google の行の人になりすませないようにする。
- 通らなかったときは、理由を区別せずに 401。
- 保存するのは、メールアドレス・入り方・役割・担当の店舗だけ。パスワード・名前・写真は保存しない。
- 手元・Compose・E2E は、Auth エミュレーター（Firebase が配る、手元で動く偽の Identity Platform）でログインする。

## 理由

- 署名の鍵とパスワードを、自分で持たずに済む。今までの共通の鍵（HS256）は、漏れれば、だれのトークンも偽造できる。
- 99.95% の稼働率の保証があり、多要素認証やほかのログイン提供元も足せる（[公式の比較](https://docs.cloud.google.com/identity-platform/docs/product-comparison)）。
- MixSim も同じ方式。
- セッションの期間を、ADR-0007 と同じ 8 時間にできる。
- 手元の「Google でログイン」で小窓を出さないのは、小窓の中身がエミュレーターの偽の画面で、開くたびの手間になるから。
- テスト用のエミュレーターを画面用と分けるのは、テストが作るアカウントが、画面の利用者の一覧にたまるから。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Google の ID トークンを API で確かめ、自前のトークン（HS256）を発行する | 署名の鍵と、パスワードの保存・上限を、自分で持ち続ける |
| MixSim と同じ配置（画面のサーバーがセッション Cookie を作る） | 画面のサーバーは DB を持たないので、人の確認が 2 か所に分かれる |
| 認可コードと PKCE を、画面のサーバーで受ける（Auth.js・Better Auth など） | シークレット・利用者の表・鍵を、自分で持つ |
| Google だけを Identity Platform にし、パスワードは自前のまま | トークンが 2 種類になり、パスワードの保存と上限が残る |
| MixSim と、利用者の一覧を分ける | 設定・OAuth クライアント・同意画面が増える。許可は `users` で決めるので、共有しても、ほかのアプリの利用者は入れない |
| だれでも Google でログインでき、自動で登録される | PRD の「ユーザー登録の画面は作らない」に反する。見知らぬ人が、1 日の費用の上限（300 円）を使える |
| 手元だけの「開発用ログイン」ボタンを足す | 手元の画面が、本番と違ってしまう |
| 手元の Google ボタンで、テストアカウントに入る | テストアカウントの入り方は `password` なので、401 になる |
| エミュレーターは 1 つのまま、テストの前に全部消す | 画面で使うテストアカウントも消える |

## 引き換え

- ADR-0007 の「ログインを自分で作ることが、この課題の範囲」という前提を外す。
- Identity Platform が止まると、新しいログインができない。入っている人は、8 時間のあいだ使える。
- 8 時間は取り消せない。漏れたときは、`revokeRefreshTokens` で新しい発行を止める。
- MixSim と、GCP プロジェクト・利用者の一覧・OAuth クライアント・同意画面の表示名（「MixSim」）・承認済みドメインを共有する。
- API と画面に、Firebase の SDK が入る。手元と CI に、Auth エミュレーターが要る。
- エミュレーターのトークンには署名が無い。本番で受け付けないよう、Cloud Run では、`FIREBASE_AUTH_EMULATOR_HOST` があれば API を起動しない。
- 手元では、Google の小窓の動きと、アカウントの切り替えを試せない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| API | `POST /login` は `{id_token}` を受け、`{token, email, expires_at}` を返す。`Authorization: Bearer` は、セッション Cookie の値を Admin SDK（`firebase.google.com/go/v4/auth`）で確かめ、`email` で `users` を引く。要求のたびに確かめる条件は、下の「Cookie の確かめ」。全体のログインの上限（ADR-0025）は残す |
| 公開しているアカウントの守り | 消すことは設定で止め、変えられたパスワードは毎日 4:00 に戻す。下の「公開しているアカウントの守り」 |
| DB | `users.sign_in`（`google` か `password`）を持つ。パスワードの列は持たない |
| 許可する人 | README のテストアカウント 2 つと、環境変数 `GOOGLE_LOGIN_USERS`（`メール:hq`、`メール:manager:店舗の ID` を、カンマで区切る）の人を、seed が `users` に作る。本番の値は Secret に置き、Git に入れない |
| 画面 | Firebase SDK で ID トークンを取り、`/api/login` へ送る。SDK には、ログインの状態を持たせない |
| 手元の Google ボタン | エミュレーターのホストが設定されているときは、小窓を出さず、固定の `google-local@example.com` でログインする。画面のホスト名では判定しない |
| エミュレーター | 画面用（`auth`。常に動く）と、テスト用（`TEST_FIREBASE_AUTH_EMULATOR_HOST`）を分ける。テスト用は、テストの間だけ動かす（[ADR-0085](0085-test-services-per-run.md)）。`scripts/e2e.sh` は、流す前にテスト用の利用者を全部消す。CI は 1 つ |
| 設定 | 画面の `IDENTITY_PLATFORM_PROJECT_ID`・`IDENTITY_PLATFORM_API_KEY` は、公開してよい（使える API とリファラーを、GCP 側で絞る） |

### Cookie の確かめ

基盤を共有する MixSim の Cookie も、署名は通る。そこで、要求のたびに次の 3 つも確かめ、外れたら 401 にする（T-526）。

- メールが確認済み
- 入り方が `users.sign_in` と同じ
- ログインから 8 時間以内（Cookie を作るまでの 5 分を足す）

### 公開しているアカウントの守り

README のパスワードでログインした人は、そのアカウントのパスワードを変えたり、消したりできる。

| されること | 守り方 |
|---|---|
| アカウントを消す | Identity Platform の設定（`disabledUserDeletion`。MixSim の Terraform が持つ）で止める |
| パスワードを変える | 設定で止められないので、毎日 4:00 に `seed -users-only` を流して戻す（変えられると、次の 4:00 までデモに入れない） |

登録を止める設定（`disabledUserSignup`）は、初めての人が Google で入れなくなるので使わない。

## 出典

- [Firebase: セッション Cookie の管理](https://firebase.google.com/docs/auth/admin/manage-cookies)
- [Firebase: Authentication Emulator に接続する](https://firebase.google.com/docs/emulator-suite/connect_auth)（Admin SDK は環境変数で接続する。エミュレーターのトークンは署名なし。本番では設定しない。小窓なしで試すときは、偽の ID トークンを `signInWithCredential` に渡す）
- [Firebase: ユーザーセッションの管理](https://firebase.google.com/docs/auth/admin/manage-sessions)（失効）
- [Google Cloud: Identity Platform と Firebase Authentication の違い](https://docs.cloud.google.com/identity-platform/docs/product-comparison)（SLA・多要素認証）
- [RFC 10017: OAuth 2.0 for Browser-Based Applications](https://www.rfc-editor.org/rfc/rfc10017)（認可コードと PKCE。選ばなかった案）
- MixSim の ADR-0002（Identity Platform を選んだ理由と、その結果）
