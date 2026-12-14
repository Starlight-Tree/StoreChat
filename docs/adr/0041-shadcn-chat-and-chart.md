# ADR-0041: 会話とグラフも、shadcn/ui の部品で作る

ステータス: Accepted ｜ 日付: 2026-12-14 ｜ テーマ: 画面の作り方 ｜ 要件: C-03、C-04、C-05、N-12

## 決めたこと

[ADR-0040](0040-tailwind-shadcn.md) で選ばなかった 2 つの案（会話の部品とグラフの置き換え）を、まとめて採る。0040 のほかの決めは変えない。

| 項目 | 決め |
|---|---|
| 会話 | shadcn/ui の MessageScroller・Message・Bubble・Marker を使う |
| グラフ | shadcn/ui の Chart（Recharts v3）を使う。棒グラフ、横向きの棒、予測の折れ線の全部 |
| 送る場所 | ページ全体ではなく、会話の欄の中を送る。入力欄は、その下に置く |
| 下へ戻るボタン | 上を読んでいるときは、「いちばん下へ」の丸いボタンを出す（MessageScroller の部品） |
| 範囲 | 画面だけ。API・DB・Go・Python は変えない |

## 理由

- 会話の送り方を、部品に任せる。回答を少しずつ出す形にするときの土台になる。
- グラフの吹き出し・幅の調整を、部品に任せられる。グラフの種類を足しやすい。
- 公開を知らせる前で、作り直しの影響を受ける利用者がいない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今の実装のまま（0040 の決め） | 今の画面には足りるが、会話とグラフを手で作り続けることになる |
| グラフと会話を、別々に移す | 切り分けは楽だが、直す画面とテストが重なり、確かめが 2 回になる |
| 会話は見た目の部品（Message・Bubble）だけ | 送り方を自分で書く部分が残り、移す利点が小さい |

## 引き換え

- 配る JavaScript が増える（全ファイルの合計、gzip で約 289KB → 408KB）。速くなる変更ではない。
- コードは減らない（直した画面のファイルは 854 → 983 行。ほかに、取り込んだ部品が約 790 行）。
- 新しい質問は、答えが短くても欄の上に寄る（下が空く）。今までは、ページの下端より先へは送らなかった。
- 会話の欄の中を送る形になるので、ページ全体の送りを前提にした所（会話の目印、ガイドの追従、画面のテスト）を直す。
- Recharts は SVG で描くので、点が非常に多いと重くなる。いまのグラフの点の数は少ない。
- 予測のグラフの線は `polyline` でなくなるので、テストの目印を直す。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 版 | CLI も依存も版を固定する |
| 読み上げ | 読み上げるのは、今と同じく、待ちの表示と答えの文（`status`）と、失敗（`alert`）だけ。会話の欄全体を `log` にしない |
| グラフの名前 | 今の `role="img"` と名前を残す。数は「表」で読める |
| 動き | グラフは動かさない。会話の送りは、動きを減らす設定に従う |
| 色 | `--chart-1`・`--chart-2` のまま |

## 出典

- [shadcn/ui: Components for Chat Interfaces](https://ui.shadcn.com/docs/changelog/2026-06-chat-components)（公式）
- [shadcn/ui: Message Scroller](https://ui.shadcn.com/docs/components/base/message-scroller)（公式）
- [shadcn/ui: Message](https://ui.shadcn.com/docs/components/base/message) ・ [Bubble](https://ui.shadcn.com/docs/components/base/bubble) ・ [Marker](https://ui.shadcn.com/docs/components/base/marker)（公式）
- [shadcn/ui: Chart](https://ui.shadcn.com/docs/components/base/chart)（公式）
