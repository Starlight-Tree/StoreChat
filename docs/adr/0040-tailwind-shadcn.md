# ADR-0040: 画面の見た目は部品ごとのクラスで書き、操作の部品はコードを取り込んで使う

ステータス: Accepted（会話とグラフは [ADR-0041](0041-shadcn-chat-and-chart.md) で置き換え） ｜ 日付: 2026-12-14 ｜ テーマ: 画面の作り方 ｜ 要件: C-14、N-12

## 決めたこと

- 画面の見た目は、部品の中に並べるクラス（Tailwind CSS v4）で書く。`app/globals.css` に残すのは、色などの変数と、全体に効く指定だけ。
- ボタン、入力欄、表、アカウントのメニューは、shadcn/ui のコードを `components/ui/` に取り込んで使う。土台の部品は Base UI。
- 見た目と動きは変えない（[設計書 3-4](../design.md) の決まりのまま）。API・DB・Go・Python は変えない。

## 理由

- 公開を知らせる前で、作り直しの影響を受ける利用者がいない。画面の部品が少ないうちが、移す量がいちばん小さい。
- Tailwind CSS と shadcn/ui は、React の画面でよく使われる組み合わせで、ポートフォリオで示せる。同じ作者のほかのアプリでは使っていない。
- メニューなどの操作の部品は、キーボードとフォーカスの扱いを自分で書かずに済む。今のメニューは、Escape・外を押す・Tab で閉じる処理を手で書いている。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今の CSS のまま | 今の画面には足りるが、この組み合わせを示せない |
| Base UI だけを足す | 手間は小さいが、Tailwind CSS を示せない |
| 完成品のライブラリ（MUI、Mantine など） | 部品の見た目がライブラリの形になり、MixSim にそろえ直す手間が大きい |
| 新しい画面から少しずつ移す | 新しい画面の予定がなく、2 通りの書き方が残る |
| shadcn/ui の会話の部品に置き換える | 会話のスクロール・目印・読み上げ用の見出しは、今のコードで E2E を通っている。見た目だけを移す |
| shadcn/ui のグラフ（Recharts）に置き換える | 今の棒グラフは短いコードで足り、置き換えると依存が増える |

## 引き換え

- クラスの並びが長くなり、部品のコードは読みにくくなる。
- 依存するパッケージが増える。
- 取り込んだ部品は、自動では新しくならない。
- Tailwind CSS の初期スタイル（Preflight）は、見出し・リスト・余白・枠線の既定を消す。必要な所は指定し直す。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 版 | パッケージは版を固定する。shadcn の CLI も版を指定して流す。MCP サーバーは足さない（CLI で足りる） |
| 設定 | `frontend/postcss.config.mjs` と、`app/globals.css` の `@import "tailwindcss";`。Preflight は外さない |
| 色の名前 | 値は今のまま、名前を shadcn/ui に合わせる。`--muted` は、今は文字の色で、shadcn/ui では背景の色なので、文字の色は `--muted-foreground` に移す。フォーカスの橙は `--ring` |
| ティール | shadcn/ui の既定のボタンは `--primary` で塗られる。ボタンの色は、今の見た目に合わせて指定し直す |
| ダークモード | 今の切り替え（OS の設定と `data-theme`）のまま。`@custom-variant dark` を両方に合わせる |
| アイコンと字体 | 今の `components/icons.tsx` と字体を使う |
| E2E | 目印にしているクラス名は、見た目の指定がなくなっても残す |

## 出典

- [shadcn/ui: Manual Installation](https://ui.shadcn.com/docs/installation/manual)（公式）
- [shadcn/ui: Theming](https://ui.shadcn.com/docs/theming)（公式）
- [shadcn/ui: Base UI as the Default](https://ui.shadcn.com/docs/changelog/2026-07-base-ui-default)（公式）
- [Tailwind CSS: Install with Next.js](https://tailwindcss.com/docs/installation/framework-guides/nextjs)（公式）
- [Tailwind CSS: Preflight](https://tailwindcss.com/docs/preflight)（公式）
- [Tailwind CSS: Dark mode](https://tailwindcss.com/docs/dark-mode)（公式）
