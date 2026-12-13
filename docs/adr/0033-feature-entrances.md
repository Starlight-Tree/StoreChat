# ADR-0033: API の入口（http）を機能ごとに持たせ、`internal/http` は組み立てだけにする

ステータス: Accepted ｜ 日付: 2026-12-14 ｜ テーマ: 構成 ｜ 要件: なし（見通しと変更のしやすさ） ｜ 置き換え: [ADR-0032](0032-feature-modules.md) の「入口は全機能を組み立てる例外」の部分

## 決めたこと

API の入口（ハンドラ）を、機能のフォルダの子フォルダ `http` に移す。`internal/http` は、組み立てだけにする。

| 場所 | 置くもの |
|---|---|
| `analytics/http` | 売上・ランキング・在庫・欠品・客単価・リピート率の入口 |
| `forecast/http` | 予測と、当たり具合の入口 |
| `chat/http` | 質問・ガイド・選べるもの・会話の履歴の入口 |
| `auth/http` | ログインの入口（ログイン試行の数え方の設定を持つ） |
| `internal/http` | 経路の登録、トークンの確認、`/health`、`/docs`。機能の入口は、使う側の interface で受け取る |
| `internal/http/api` | 契約（`openapi.yaml` から作った型と interface）。今のまま 1 つ。生成のしかたは変えない |
| `internal/httpkit`（新） | 入口の共通部: エラーの返し方、ログインした人の番号の受け渡し、集計・予測の結果を API の型にする変換 |

- 各機能の入口は、契約の interface のうち、自分の操作だけを実装する。`internal/http` が、機能ごとの interface（操作の集まり）を宣言して、それを 1 つに束ねて契約を満たす。`cmd/` が、各機能の入口を作って渡す。
- 集計・予測の結果を API の型にする変換は、`chat/http` も使う（質問の答えが、集計の結果を含む）。機能の入口どうしは import しないので、変換は `httpkit` に置く。
- import の規則（`internal/architecture` のテスト）は、次のように足す。
  - 機能の `http` は、自分のルート・ほかの機能のルート・`http/api`・`httpkit` を import してよい。ほかの子フォルダと、`internal/http` は import しない。
  - ほかの子フォルダ（`postgres`・`claude`・`identity`）は、`http/api` と `httpkit` を import しない。
  - ルートは、`httpkit` と `http/api` を import しない（今の規則のまま）。
  - `internal/http` は、`http/api`・`httpkit`・ルートだけを import する。

## 理由

- 1 機能のコードが、型・規則・SQL・入口まで、1 つのフォルダに収まる。ADR-0032 で残した例外（入口だけが全機能を知る）が、組み立てだけの役目に小さくなる。
- 契約は、1 つの `openapi.yaml` と 1 つの生成物のまま。機能ごとの入口は、同じ型を使うので、型が機能ごとに重複しない。
- `openapi.yaml` の操作は、すでに機能ごとのタグ（`auth`・`analytics`・`forecast`・`chat`・`system`）が付いていて、入口の分け方と一致する。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 入口を `internal/http` に集める（ADR-0032 のまま） | 動くが、1 機能のコードが 2 か所に分かれる。機能の独立を、入口では検査できない |
| タグごとに契約を生成し直す（oapi-codegen の `include-tags`） | 型が機能ごとに重複する。`chat` の答えが集計の結果の型を含むので、重複した型の変換が要る。契約も 5 つに増える |
| 結果の変換を、機能の `http` に置き、`chat/http` が `analytics/http` を import する | 機能の子フォルダどうしの import になり、ADR-0032 の規則 2 を崩す |
| 変換を、`chat/http` に重ねて書く | 同じ変換が 2 か所になり、片方だけ直し忘れる |

## 引き換え

- `httpkit` が、集計・予測・質問のルートを import する。入口の共通部が、複数の機能を知る（入口の層に限る。ルートは `httpkit` を知らない）。
- 機能の入口が増えるので、組み立て（`cmd/`）の引数が増える。
- ハンドラのテストは、機能ごとのフォルダに移る（中身は変えない）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 画面・API・DB・`openapi.yaml` | 変えない。生成物（`http/api`）も変わらない |
| 段階 | ① `httpkit` を作り、エラー・番号の受け渡し・変換を移す ② 機能ごとに 1 コミットで、入口を子フォルダへ（`auth` → `forecast` → `analytics` → `chat`）。`internal/http` に、機能ごとの interface と束ねる所を作る ③ import の規則のテストを、上の規則に直す ④ 設計書・ADR-0032 の状態・walkthrough を直す |
| 各段階の確認 | `go build`・`go vet`・全テスト。②のあとに、E2E（Hurl・Playwright） |
| テスト | 中身は変えない（置き場所と import だけ） |
| ADR-0032 | 状態を「Accepted（入口の扱いは 0033 で置き換え）」にする。本文は書き換えない |

## 出典

- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)（`include-tags` でタグごとの生成ができる。v2.9.0 のソースで確認した。この案は、型の重複のため採らない）
- [Go Code Review Comments: Interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)（interface は使う側に置く。束ねる側の `internal/http` が、機能ごとの interface を宣言する）
- [Go and a Package Focused Design](https://blog.gopheracademy.com/advent-2016/go-and-package-focused-design/)（依存先ごとの子フォルダ、`main` で組み立て）
