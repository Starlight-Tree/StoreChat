# ADR-0002: 画面・API・DB・AI に分け、ブラウザは API を直接呼ばない

ステータス: Accepted ｜ 日付: 2026-12-10 ｜ テーマ: 構成 ｜ 要件: N-01、N-05

## 決めたこと

アプリを 4 つの部品に分ける。

| 部品 | 役割 | 技術 |
|---|---|---|
| 画面 | 質問を受け、答えをグラフと表で見せる | Next.js（TypeScript） |
| API | ログインを確かめ、集計する | Go、Gin |
| DB | データを持つ | PostgreSQL |
| AI | 質問文を読み、使う集計を選ぶ | Claude API |

質問 1 つは、次の順に流れる。

```mermaid
sequenceDiagram
  participant B as ブラウザ
  participant W as 画面のサーバー
  participant A as API
  participant L as AI
  participant D as DB
  B->>W: 「関東の先月の売上は？」
  W->>A: 質問（ログインの証明つき）
  A->>L: 質問文
  L-->>A: 使う集計と条件
  A->>D: 集計
  D-->>A: 数字
  A-->>W: 結果
  W-->>B: グラフと表
```

- ブラウザが話す相手は、画面のサーバーだけ。API は、画面のサーバーが代わりに呼ぶ。
- AI は、使う集計を選ぶだけ。数字は、API が DB から出す。

## 理由

- API を Go で作ることは、課題の必須要素。
- ログインの証明をブラウザのプログラムが持つと、悪意のあるプログラムが画面に紛れ込んだときに盗まれる。画面のサーバーが持てば、ブラウザのプログラムからは見えない。
- AI は計算を間違えることがあり、間違えても見分けられない。数字を DB から出せば、答えは集計の結果と必ず一致する。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| API も Next.js で作る | Go の API が必須要素 |
| ブラウザから API を直接呼ぶ | ログインの証明を、ブラウザのプログラムが持つことになる |
| AI に数字も答えさせる | 間違えても気づけない |
| Gin を使わず、Go の標準機能だけで作る | 教材が Gin で、同じ書き方で進められる |
| 画面と API を別のリポジトリにする | API の仕様とテストを、1 か所で管理できなくなる |

## 引き換え

- 画面のサーバーを経由する分、中継のコードが増える。
- 動かすサーバーが、画面と API の 2 つになる。

## 作るときの決まり

- リポジトリは 1 つ。画面は `frontend/`、API は `backend/`。
- 画面のサーバーが中継する先は、決めておいた API の URL だけ。ブラウザから届いた URL へは送らない。
- 例外: API 仕様の試し打ちのページ（`/docs`）だけは、ブラウザが API を直接呼ぶ（ADR-0022）。

## 出典

- [Next.js: Backend for Frontend](https://nextjs.org/docs/app/guides/backend-for-frontend)（公式。画面のサーバーが API を代わりに呼ぶ形と、中継先を固定する例）
- [RFC 10017](https://www.rfc-editor.org/rfc/rfc10017.html) 6.1（原典。OAuth 向けの文書で、考え方を参考にした）
- [tdd-tutorial](https://github.com/tmhashimoto/tdd-tutorial)（教材。Go と Gin）
