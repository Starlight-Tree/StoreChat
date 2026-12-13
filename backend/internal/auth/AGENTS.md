# auth: ログイン

ログインの確認と、ユーザー。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | ログインの結果の型とエラー、試行の数え方 |
| `identity/` | Identity Platform での確認 |
| `postgres/` | ユーザーの表 |
| `http/` | `/login` の入口 |

## import

- ほかの機能は、`access` のルートだけ使える。
- ルートは、子フォルダを使わない。子フォルダは、ほかの子フォルダを使わない。
- `http/api` と `httpkit` を使うのは、`http/` だけ。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- パスワードは、アプリで保存しない。
- ログインできない理由は、利用者に区別して返さない。
- パスワード・トークンは、ログに出さない。
- 入口（`http/`）は、`openapi.yaml` から作った返事の型を返し、最初に `httpkit.RequestContext` で要求の `context` を取り出す。想定外の失敗は `error` のまま返す（500 になり、理由はログにだけ出る）。

## 変える前に読む

- [ADR-0025](../../../docs/adr/0025-login-global-limit.md) ログインは、メールアドレスごとの上限に加えて、API 全体でも 1 分に 60 回までにする
- [ADR-0029](../../../docs/adr/0029-identity-platform-login.md) ログインを Identity Platform（Google と、デモ用のメール・パスワード）にし、人を確かめるのは API だけにする
- [ADR-0030](../../../docs/adr/0030-open-google-login.md) Google のログインは、だれでもでき、初回のログインで本部のユーザーとして登録する
