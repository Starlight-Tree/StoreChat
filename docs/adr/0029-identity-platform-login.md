# ADR-0029: ログインを Identity Platform（Google と、デモ用のメール・パスワード）にし、人を確かめるのは API だけにする

ステータス: Accepted（Google でログインできる人は、[ADR-0030](0030-open-google-login.md) で置き換え。2026-12-14 に、手元の Google ログインと、テスト用のエミュレーターを追記） ｜ 日付: 2026-12-13 ｜ テーマ: 認証方式 ｜ 要件: N-05〜N-07

これは [ADR-0007](0007-authentication.md) を置き換え、[ADR-0025](0025-login-global-limit.md) の一部（メールアドレスごとの上限・パスワードの計算）を置き換える。

Google でログインできる人は、[ADR-0030](0030-open-google-login.md) で、許可した人だけから、だれでもに替えた。そのほか（Identity Platform を使うこと、人を確かめるのは API だけにすること）は、そのまま残る。

## 決めたこと

ログインを Identity Platform（Google の認証サービス。Firebase Authentication と同じ仕組み）にする。入り方は 2 つ。

- Google でログイン（許可した Google アカウント）
- メールアドレスとパスワード（README のテストアカウント 2 つ）

パスワードの保存と確認は、Identity Platform が行う。StoreChat は、パスワードを持たない。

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

- **人を確かめるのは API だけ。** 画面のサーバーは、中継するだけ（ADR-0002 のとおり）。
- ログインのとき、API は ID トークンの署名・発行元・対象・期限を確かめ、さらに、ログインの方法・メールの確認・つい先ほどのログイン（5 分以内）を確かめる。通したら、セッション Cookie（8 時間）を作る。
- 質問のたびに、API は Cookie の値を、Google の公開鍵で確かめる。API は、署名の秘密の鍵を持たない。
- 通すのは、`users` に行がある人だけ。行には、メールアドレス・役割・担当の店舗（[ADR-0014](0014-roles.md)）・入り方（`google` か `password`）を持つ。**入り方が違えば通さない。** メール・パスワードは、だれでもアカウントを作れる（API キーを知っていれば）ので、メールの確認がないアカウントで、Google の行の人になりすませないようにする。
- 通らなかったときは、理由を区別せずに 401。
- 許可する Google アカウントは、環境変数 `GOOGLE_LOGIN_USERS`（`メール:hq`、`メール:manager:店舗の ID` を、カンマで区切る）から、seed が `users` に作る。本番は Secret に置き、Git には入れない（公開リポジトリのため）。
- 保存するのは、メールアドレスと役割と店舗だけ。パスワードのハッシュは、DB から無くす。名前・写真は保存しない。
- 手元・Compose・E2E は、Auth エミュレーター（Firebase が配る、手元で動く偽の Identity Platform）でログインする。

## 理由

- **署名の鍵・利用者・パスワードを自分で持たない。** いまのトークンは、API が持つ共通の鍵（HS256）で署名する。漏れれば、だれのトークンも偽造できる。この案では、API が持つのは公開鍵だけ。鍵の入れ替えは Google が行う。
- **パスワードの扱いを自分で書かない。** 保存・照合・入れ替えは、Identity Platform の役目。Argon2id の計算（ADR-0025 の理由）も要らなくなる。
- **Identity Platform は、99.95% の稼働率の保証（SLA）と、多要素認証・ほかのログイン提供元を足す余地を持つ**（[公式の比較](https://docs.cloud.google.com/identity-platform/docs/product-comparison)）。
- **管理型の認証サービスを使うのが、実務の標準。** ベンダーの資料は、自前で作るのはまれだとしている（独立した調査は見つからなかった）。MixSim も同じ方式にしている。
- **セッションの期間を 8 時間にできる**（MixSim は 14 日）。ADR-0007 の期限と同じ。
- 人の保証を API に残すので、ブラウザは API を直接呼ばず、画面は中継だけ、という構成（ADR-0002）が変わらない。
- **手元の「Google でログイン」は、小窓を出さない（2026-12-14 に追記）。** 手元の小窓に出るのは、エミュレーターの偽のログイン画面で、開発で画面に入るたびの手間になる。署名のない偽の ID トークンを `signInWithCredential` に渡すのは、Firebase の公式が、小窓なしで試す方法として案内している。本番は、署名のないトークンを受け付けない。
- **テスト用のエミュレーターは、画面用と分ける（2026-12-14 に追記）。** テストは毎回新しいアカウントを作るので、画面と同じエミュレーターを使うと、利用者の一覧にたまる（2026-12-14 に 206 件）。DB を `db` と `test-db` に分けているのと同じ形にする。Firebase の公式はテストの合間の消去を案内していて、分けておけば、画面の利用者を残したまま消せる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Google の ID トークンを API で確かめ、自前のトークン（HS256）を発行する | 署名の鍵と、パスワードの保存・上限を、自分で持ち続ける。検証の中身（メールの確認・nonce・許可）を、自分で書いて保つ |
| MixSim と同じ配置（画面のサーバーがセッション Cookie を作る） | 画面のサーバーは DB を持たないので、許可の確認が API 側に残り、人の保証が 2 か所に分かれる |
| 認可コードと PKCE を、画面のサーバーで自前で受ける（Auth.js・Better Auth など） | RFC 10017 の流れに沿う。ただし、クライアントのシークレット・利用者の表・鍵を、自分で持つ。MixSim は、これを理由に Identity Platform へ移した |
| Google だけを Identity Platform にし、パスワードは自前のまま | トークンが 2 種類になり、パスワードの保存と上限が残る |
| MixSim と、利用者の一覧を分ける（別の GCP プロジェクト、またはテナント） | 設定・OAuth クライアント・同意画面が増える。許可は `users` で決めるので、一覧を共有しても、ほかのアプリの利用者は入れない |
| だれでも Google でログインでき、自動で登録される | PRD の「ユーザー登録の画面は作らない」に反する。見知らぬ人が、1 日の費用の上限（300 円）を使える |
| 手元だけの「開発用ログイン」ボタンを足す | 手元の画面が、本番と違ってしまう |
| 手元の Google ボタンで、テストアカウントに入る | テストアカウントの入り方は `password` なので、Google として入ると 401。パスワードのログインを呼ぶと、ボタンの名前と中身がずれ、パスワードをブラウザーに渡すことになる |
| エミュレーターは 1 つのまま、テストの前に全部消す | 画面で使うテストアカウントも消えて、作り直しが要る |
| 1 つのエミュレーターを、プロジェクト ID で分ける | API キーで呼ぶログインまで分かれるとは、公式の資料で確かめられなかった |
| テストのたびに、使い捨てのエミュレーターを立てる（Testcontainers） | 開発コンテナに Docker のソケットを渡していないので、テストから立てられない |

## 引き換え

- **課題の範囲から外れる。** ADR-0007 は「ログインを自分で作ることが、この課題の範囲」としていた。この ADR は、その前提を外す。
- **ログインの入口（Identity Platform）が止まると、新しいログインができない。** 入っている人は、8 時間のあいだ使える（公開鍵は、取ってあれば使える）。
- **8 時間は取り消せない。** 質問のたびに失効を確かめると、Firebase への問い合わせが毎回増えるので、確かめない（ADR-0007 の「毎回調べる案」を選ばなかったのと同じ理由）。漏れたときは、`revokeRefreshTokens` で新しい発行を止め、必要なら確認を失効つきに替える。
- **MixSim と共有する物がある**（同じ GCP プロジェクト `mixsim-app`）。利用者の一覧、Google の OAuth クライアント、同意画面の表示名（MixSim と同じ）、承認済みドメイン。承認済みドメインへ StoreChat の画面の URL を足すのは、MixSim の Terraform の変更になる。同じ `demo@example.com` は、すでに一覧にある（MixSim が作った）。
- **API に、権限と依存が増える。** Admin SDK（Go）と、セッション Cookie を作る権限（役割を 1 つ作って API のサービスアカウントに付ける）。画面にも Firebase SDK が入る。
- **手元と CI に、Auth エミュレーター（`firebase-tools`）が要る。** エミュレーターのトークンには署名が無い。本番で受け付けないよう、Cloud Run 上では、`FIREBASE_AUTH_EMULATOR_HOST` があれば API を起動しない。
- メール・パスワードのログインを有効にすると、API キーを知っていればだれでもアカウントを作れる。作られても、`users` に行がなければ入れない。
- **手元では、Google の小窓の動き（取り消し・ブロックの表示）と、アカウントの切り替えを試せない。** 小窓は、本番で本人が確かめる。
- **開発コンテナのサービスが 1 つ増える。** 反映には、開発コンテナの作り直しが要る。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| API | `POST /login` の本文を `{id_token}` に替え、応答は `{token, email, expires_at}`。`Authorization: Bearer` は、セッション Cookie の値を Admin SDK で確かめ、`email` で `users` を引く。全体のログインの上限（ADR-0025）は残し、メールアドレスごとの上限は無くす。`openapi.yaml` を直し、型を作り直す |
| Admin SDK | Go の `firebase.google.com/go/v4/auth` を使う。ID トークンの確認・セッション Cookie の作成と確認の関数名と、エミュレーターでの動きは、Red の前に確かめる。セッション Cookie の期間は 5 分〜2 週間の範囲で決められる（8 時間は範囲内。実装の前に公式で確かめる） |
| DB | 次の番号の migration で、`users.password_hash` を無くし、`users.sign_in text NOT NULL CHECK (sign_in IN ('google','password'))` を足す。列を落とすのはデータの削除なので、実行の前に承認を得る |
| seed | `-users-only`: README のテストアカウント 2 つ（本部・新宿店の店長。入り方は `password`）と、`GOOGLE_LOGIN_USERS` の人（入り方は `google`）を `users` に作る。Identity Platform の側の利用者は、手元はエミュレーターへ、本番は `ops/identity-platform/create-user.sh`（MixSim の `create-demo-user.sh` と同じ形。パスワードは端末で聞く）で作る |
| 画面 | ログイン画面に「Google でログイン」とメール・パスワードの欄。Firebase SDK で ID トークンを取り、`/api/login` へ送る。SDK は、ログインの状態を持たない（メモリーだけ）。左下のメールアドレスの表示は、API の応答の `email` を使う |
| 手元の Google ボタン | Auth エミュレーターを使うとき（エミュレーターのホストが設定されているとき。開発コンテナと CI）は、小窓を出さず、固定の Google アカウント `google-local@example.com` の偽の ID トークンで、`signInWithCredential` を使ってログインする。画面のホスト名（localhost かどうか）では判定しない。本番は小窓のまま |
| 手元のエミュレーター | 画面用（`auth`。9099 をホストに転送）と、テスト用（`test-auth`）の 2 つ。テストは、`TEST_FIREBASE_AUTH_EMULATOR_HOST` があればそちらを使う。`scripts/e2e.sh` は、流す前にテスト用の利用者を全部消す。CI は 1 つ（毎回まっさら） |
| 設定 | 画面: `IDENTITY_PLATFORM_PROJECT_ID`・`IDENTITY_PLATFORM_API_KEY`（公開してよい。使える API とリファラーを、GCP 側で絞る）。API: プロジェクト ID。Secret: `storechat-google-login-users`。Terraform（StoreChat）: Web 用の API キー・セッション Cookie を作る役割。Terraform（MixSim）: 承認済みドメインに StoreChat の画面を足す |
| テスト | 単体（Auth エミュレーター）: 署名・期限・ログインの方法・メールの確認・古いログイン・許可なし・入り方の不一致・エミュレーターの変数があるときの起動の拒否。Hurl と E2E: エミュレーターでログイン。Google の窓そのものは自動で確かめず、本人が実画面で 1 回 |
| 文書 | ADR-0007 を Superseded、ADR-0025 の一部を置き換え（INDEX も）。要件定義（N-05〜N-07）・テストリスト・設計書・Design Doc・`openapi.yaml`・README のログインの説明。ロードマップは、ステップの構成から組み直す |

## 出典

- [Firebase: セッション Cookie の管理](https://firebase.google.com/docs/auth/admin/manage-cookies)
- [Firebase: Authentication Emulator に接続する](https://firebase.google.com/docs/emulator-suite/connect_auth)（Admin SDK は環境変数で接続する。エミュレーターのトークンは署名なし。本番では設定しない。小窓なしで試すときは、偽の ID トークンを `signInWithCredential` に渡す）
- [Firebase: ユーザーセッションの管理](https://firebase.google.com/docs/auth/admin/manage-sessions)（失効）
- [Google Cloud: Identity Platform と Firebase Authentication の違い](https://docs.cloud.google.com/identity-platform/docs/product-comparison)（SLA・多要素認証）
- [RFC 10017: OAuth 2.0 for Browser-Based Applications](https://www.rfc-editor.org/rfc/rfc10017)（認可コードと PKCE。選ばなかった案）
- MixSim の ADR-0002（Identity Platform を選んだ理由と、その結果）
