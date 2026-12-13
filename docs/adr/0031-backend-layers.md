# ADR-0031: backend の構成を domain・usecase・adapter の 3 層にし、依存を外から中へだけ向ける

ステータス: Superseded（[ADR-0032](0032-feature-modules.md) で置き換え） ｜ 日付: 2026-12-14 ｜ テーマ: 構成 ｜ 要件: なし（見通しと変更のしやすさ）

## 決めたこと

`backend/internal/` を、役割で 3 つに分ける。

| 層 | 置くもの | 知っていてよいもの |
|---|---|---|
| domain | 規則と型。集計の問い・期間、店舗の見られる範囲、利用上限と費用の規則、断りの理由 | 何も知らない |
| usecase | 流れ。質問に答える、ガイドで答える、ログインする、履歴を読む。外部（DB・AI・ログイン基盤）は、ここで小さな interface として宣言する | domain |
| adapter | 外とのつなぎ。`http`（入口。`openapi.yaml` から作った型を含む）、`postgres`（SQL）、`claude`（AI）、`identity`（ログイン基盤） | usecase、domain |

- 依存は、adapter → usecase → domain の 1 方向だけ。逆は作らない。部品の組み立ては `cmd/` だけが行う。
- interface は、使う側に、使う操作だけを宣言する。テストの差し替えのためだけには作らない（テストは本物の DB で流す）。
- 依存の向きは、CI のコードの検査（import の規則）で確かめる。

## 理由

- 今の構成（機能ごとの `auth`・`analytics`・`chat`…）は、Go 公式の server の例と同じ形で、誤りではない。ただ、規則と SQL が同じパッケージにあり、入口（`server`）が実装の型を直接知っているため、「どこに何があるか」がフォルダから読めない。
- Go では、interface は、値を使う側のパッケージに置く（Go Code Review Comments）。実装側は、具体の型を返す。
- 外側が内側を参照し、内側は外側を知らない、という向きにすると、規則を DB・AI・HTTP なしで読める・試せる（Three Dots Labs）。
- 外部の技術ごとにフォルダを分ける（`adapter/http`・`adapter/postgres`）やり方は、Ben Johnson の構成（domain を中心に、実装を依存先ごとに分ける）と、実際のチームの例（HUMAN Security）にある。
- 層は 3 つまでにする。Go では層の入れすぎが読みにくさを増やす、という批判が多い。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今のまま（機能ごとのパッケージ） | 公式の形。ただ、規則と SQL の同居と、入口が実装の型を知ることが残る |
| go-clean-arch v4 の形（domain・service・repository・rest の 4 つ。mockery で mock を作る） | この課題の流れ（service）は `chat` が中心で、層が薄くなる。作者も、特定の版を勧めてはいない |
| 垂直スライス（機能ごとに入口から DB まで 1 フォルダ） | AI との相性がよいという記事はあるが、比べた測定は見つからなかった。利用上限・店舗の範囲のように、機能をまたぐ規則が多く、重複する（私の判断） |
| 層を 4 つ以上に分ける | 規則が薄く、空の層ができる |

## 引き換え

- 動くファイルが約 85 個。差分は大きい（動作は変えない）。
- domain は薄い。型と、小さな規則だけになる。
- interface の宣言が、使う側に増える。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 画面・API・DB | 変えない |
| 進め方 | 段階ごとに 1 コミット。各段階で、`go build`・`go vet`・全テストが通る。API に触れた段階は E2E（Hurl・Playwright）も流す |
| 段階 | ① `server` が使う操作を、使う側の interface にする ② domain を切り出す ③ SQL と AI の呼び出しを adapter へ移し、usecase を分ける ④ import の規則の検査を CI に足す ⑤ 設計書・README を直す |
| テスト | 動作を変えないので、テストの中身は変えない（置き場所と import だけ） |

## 出典

- [Organizing a Go module](https://go.dev/doc/modules/layout)（公式。server は `internal/` に置き、`cmd/` に main を置く）
- [Go Code Review Comments: Interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)（公式の wiki。interface は使う側に置く。差し替えのためだけに実装側で作らない）
- [How to implement Clean Architecture in Go](https://threedots.tech/post/introducing-clean-architecture/)（Three Dots Labs。ports・adapters・依存の向き）
- [bxcodec/go-clean-arch](https://github.com/bxcodec/go-clean-arch)（v4。使う側の interface、`internal`、service 中心。作者は版の優劣を言わない）
- [Standard Package Layout](https://medium.com/@benbjohnson/standard-package-layout-7cdbc8391fc1)（Ben Johnson。domain を中心に、実装は依存先ごとに分ける）
- [Finding The Best Go Project Structure — Part 2](https://www.humansecurity.com/tech-engineering-blog/finding-the-best-go-project-structure-part-2/)（HUMAN Security。`adapter/http`・`adapter/mysql`）
