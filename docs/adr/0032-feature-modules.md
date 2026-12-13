# ADR-0032: backend を機能ごとに分け、機能のルートに型と規則、実装を依存先ごとの子フォルダに置く

ステータス: Accepted（入口の扱いは [ADR-0033](0033-feature-entrances.md) で置き換え） ｜ 日付: 2026-12-14 ｜ テーマ: 構成 ｜ 要件: なし（見通しと変更のしやすさ） ｜ 置き換え: [ADR-0031](0031-backend-layers.md)

## 決めたこと

`backend/internal/` を、機能ごとのフォルダに分ける。1 つの機能のフォルダは、2 つの部分でできている。

| 部分 | 置くもの | 知っていてよいもの |
|---|---|---|
| ルート | 型・規則・流れ。外部とつなぐ操作は、ここで小さな interface として宣言する | 外部の技術（DB・HTTP・AI・ログイン基盤）を知らない。自分の子フォルダも知らない |
| 子フォルダ | interface の実装。使う技術ごとに分ける（`postgres`・`claude`・`identity`） | 自分のルートと、他の機能のルート |

| フォルダ | ルートにあるもの | 子フォルダ |
|---|---|---|
| `access` | 店長が見られる範囲 | なし |
| `analytics` | 集計の問い・結果・期間と比べ方の規則 | `postgres`（SQL） |
| `forecast` | 予測の型・日数の規則 | `postgres` |
| `usage` | 利用上限・費用の計算・会話の履歴の型 | `postgres`（質問の記録・上限・履歴） |
| `auth` | ログイン結果の型・エラー・ログイン試行の数え方 | `identity`（Identity Platform）、`postgres`（ユーザー） |
| `chat` | 質問・ガイドに答える流れ、使う側の interface | `claude`（AI の呼び出し） |
| `http` | 入口。全機能を組み立てる（例外）。`api/` は `openapi.yaml` から作った型 | なし |

依存の規則は、次の 4 つ。

1. ルートは、外部の技術と、自分の子フォルダを import しない。
2. 子フォルダは、他の機能の子フォルダを import しない。
3. 機能のルートが import してよい、ほかの機能のルートは、`chat` → `analytics`・`forecast`・`usage`・`access`、`analytics`・`forecast`・`auth` → `access` だけ。`usage` と `access` は、どこも import しない。
4. `http` は、ルートと生成した型だけを import する（子フォルダは import しない）。子フォルダを作って渡すのは `cmd/` だけ。

- interface は、使う側のルートに、使う操作だけを宣言する。差し替えのためだけには作らない（テストは本物の DB で流す）。
- `db`・`dbtest`・`seed`・`authtest`・`e2e/fakeai` は、今のまま（インフラの補助）。
- 規則は、CI のコードの検査（import の規則）で確かめる。

## 理由

- 実際の import を調べると、`analytics`・`forecast`・`auth` は `access` だけを使い、ほかの機能を使うのは `chat` だけ。循環はない。機能がこれだけ独立しているので、機能ごとに分けられる。
- 型を中心のルートに置き、実装を依存先ごとの子フォルダに分け、`main` が組み立てる（Ben Johnson の 4 つの規則。例は `benbjohnson/wtf`。ルートに型、`http`・`sqlite`・`mock` が子フォルダ）。外側が内側を参照し、逆はない（Three Dots Labs）。
- 1 機能のコードが 1 か所にあれば、読む人も AI も、読む範囲が小さくて済む。AI での効果を比べた測定は見つからなかった（記事と実務者の意見）。
- Go 公式の server の例も、`internal/` の下に機能ごとのフォルダ（`auth`・`metrics`・`model`）を置く形。
- 機能ごとの分割と、境界の検査を組み合わせる形が、今の実務の方向として語られている（ブログ中心。数字は確かめられていない）。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 層が先（ADR-0031: domain・usecase・adapter） | 規則の置き場所は決まるが、1 機能が 3 つの層のフォルダに散る。機能の独立を、層の検査では確かめにくい。この ADR が置き換える（段階 1・2 の成果は使う） |
| go-clean-arch v4 の形（domain・service・repository・rest） | 層が先の形で、同じ理由。作者も、特定の版を勧めていない |
| 機能ごとに入口（http）も分ける | `openapi.yaml` から作る interface が、全機能で 1 つ。機能ごとに分けると、束ねる仕掛けが増える。入口は 1 か所の例外にする |
| 機能どうしを、まったく import しない | `chat` が集計・予測・上限を使うので成り立たない |

## 引き換え

- `http` だけは、全機能を知る（組み立て役）。
- 利用上限の削除処理（`Purge`）が、`users` の行も消す。`usage` と `auth` が、SQL で 1 か所つながる。今のまま残し、見直しは、必要になったときにする。
- 子フォルダの名前が重なる（`analytics/postgres` と `usage/postgres`）。`cmd/` と統合テストでは、import に別名を付ける。
- 段階 2 で作った `domain/` は、機能のルートに戻る（ファイルの中身は同じで、置き場所だけ変わる）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 画面・API・DB | 変えない |
| 段階 | ① `server` が使う操作を、使う側の interface にする（済み）② 型と規則を、実装から分ける（済み）③ 機能ごとに 1 コミットで、型をルートへ、実装を子フォルダへ（`access` → `analytics` → `forecast` → `usage` → `auth` → `chat`）④ `server` → `http`、`api` → `http/api`（`go generate` と CI の検査を直す）⑤ import の規則の検査を CI に足す ⑥ 設計書・README・ADR を直す |
| 各段階の確認 | `go build`・`go vet`・全テスト。④のあとに、E2E（Hurl・Playwright） |
| テスト | 中身は変えない。置き場所・import・別名だけ |
| ADR-0031 | 状態を「Superseded（0032 で置き換え）」にする。本文は書き換えない |

## 出典

- [Organizing a Go module](https://go.dev/doc/modules/layout)（公式。server は `internal/` の下に機能ごとのフォルダ、`cmd/` に main）
- [Go Code Review Comments: Interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)（公式の wiki。interface は使う側に置く）
- [Go and a Package Focused Design](https://blog.gopheracademy.com/advent-2016/go-and-package-focused-design/)（Ben Johnson の 4 つの規則: ルートは型、依存ごとの子フォルダ、mock、main で組み立て）
- [benbjohnson/wtf](https://github.com/benbjohnson/wtf)（上の規則の実例。ルートに型、`http`・`sqlite`・`inmem`・`mock`）
- [How to implement Clean Architecture in Go](https://threedots.tech/post/introducing-clean-architecture/)（Three Dots Labs。依存の向き）
- [bxcodec/go-clean-arch](https://github.com/bxcodec/go-clean-arch)（層が先の例。作者は版の優劣を言わない）
