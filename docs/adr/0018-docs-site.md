# ADR-0018: docs/ の文書と API 仕様を、Web サイトにして公開する

ステータス: Accepted ｜ 日付: 2026-12-12（2026-12-14 に「コードツアー」、2026-12-15 にメニューのまとめ方と見た目、左の欄を畳む動き、文書サイトの絵、ページの上のタブ、右の目次、左の欄の位置、ヘッダーを追記） ｜ テーマ: ドキュメントサイト

## 決めたこと

`docs/` の文書を、書き換えずに Web サイトにして公開する。API 仕様（`openapi.yaml`）も、同じサイトで読めるようにする。文書を `main` にプッシュすると、サイトも作り直される。

| 見るもの | 元のファイル | ページにする道具 |
|---|---|---|
| 文書 | `docs/` の Markdown | [Zensical](https://zensical.org/)（Markdown から Web サイトを作る） |
| API 仕様 | `openapi.yaml` | [Redoc](https://github.com/Redocly/redoc)（API 仕様を 1 ページで表示する） |
| コードツアー（2026-12-14 に追加） | ツアー（`.tours/chat-question.tour`）と、ツアーが指すコード | `scripts/build-docs.py` が Markdown を作り、Zensical がページにする |

置き場所は、GitHub Pages。

「コードツアー」は、チャットの質問が答えになるまでを、手順ごとの説明と実際のコードを並べて読むページ。名前は、もとの道具（CodeTour）にそろえた（2026-12-15 まで「コードの順路」）。ツアーのファイルは、VS Code の拡張機能 [CodeTour](https://github.com/microsoft/codetour) の形にする。

## 理由

- 今の文書を書き換えずに出せる。試しに作って、HTML の表・Mermaid の図（14 枚）・文書どうしのリンク・日本語の見出しへのリンクが、そのまま使えた。
- 文書は、GitHub の画面でも、今までどおり読める。
- 費用がかからない。
- コードツアーを置いておけば、読むたびに AI に頼まなくてよく、URL で人にも見せられる。
- 左のメニューは少なくする。項目が多いと、全部を開いて見る時間がない。
- タブの絵は、アプリと文書を並べて開いても見分けられるようにする。
- ロードマップ・企画と要件・設計・検証は中身が多いので、ページの上のタブで分ける。見比べるもの（ER 図と DB スキーマ、機能一覧と受入条件）は、同じタブに置く。
- 左の欄は、アプリと同じように画面の左端に置く。畳んだ帯も端に収まる。
- 広い画面には、ヘッダーを出さない。アプリにもヘッダーはなく、部品は左の欄に収まる。本文が上から始まる。

## 選ばなかった案

| 案 | 選ばなかった理由 |
|---|---|
| [Blume](https://useblume.dev/) | API 仕様の表示が最初から付く。しかし、試しに作ると Mermaid の図がコードのまま出た（図が使えるのは [`.mdx` だけ](https://useblume.dev/docs/content/syntax)）。`.md` を `.mdx` に変えると、GitHub の画面では文書として表示されない。HTML の表の中のリンクも切れた |
| Material for MkDocs | 直すのは重大な不具合だけになり、[2027-05-05 で終わる](https://squidfunk.github.io/mkdocs-material/)。後継が Zensical |
| サイトを作らず、GitHub の画面で読む | API 仕様が、読める形にならない |
| コードツアーを置かず、読むたびに AI に頼む | 毎回頼む手間がかかり、人に URL で見せられない |
| コードツアーを、VS Code の CodeTour だけで読む | VS Code と拡張機能が要る |
| コードツアーを、API 仕様のような 3 列の専用ページにする | HTML を自分で作って保つことになり、サイトのメニューと検索も使えない |
| コードの抜粋を、`docs/` に書き写して置く | コードを直すと、抜粋が古くなる |
| メニューを README の分類どおりに並べ、分類を折りたたむ（2026-12-15 まで） | 開くと 16 項目になり、全部を押して見る時間がない |
| 一部のページをメニューから外し、本文のリンクだけでたどる | その場で読めない |
| 分類ごとに 1 ページ（4 項目） | まとめすぎで、何があるかがメニューから分からない |
| 左の欄を畳めないままにする | 本文と表の幅が、狭いままになる |
| 中身の多いページを 1 ページのまま、右の目次で飛ぶ | 長すぎて、目当ての所を探しにくい |
| 1 ページの中でタブを切り替える（中身を隠す） | ページ内リンクが、隠れた所を指すおそれがある |
| 右の目次の列を出す（2026-12-15 まで） | タブに分けて 1 ページの見出しが減った。本文と表を広く使う |
| 左の欄と本文を、まとめて画面の中央に置く（テーマの既定。2026-12-15 まで） | アプリと並びが違い、左の欄の外に余白が残る |
| 広い画面でも、ヘッダーを出す（テーマの既定。2026-12-15 まで） | アプリと並びが違い、本文の上が部品の帯でふさがる |
| ヘッダーを、下にスクロールしたときだけ隠す（テーマの標準の機能） | 開いた直後は、帯が残る |
| テーマの HTML の型を書き換えて、部品を左の欄に置く | テーマの型を写して持つことになり、版を上げるたびに合わせ直す |
| タブの中身を、左のメニューの子の項目にする | 左のメニューの項目が増える |
| StoreChat の説明とコードツアーも、タブで分ける | 説明は短い。ツアーは、手順を順に読む |
| ロードマップを、Phase ごとのタブにする | タブが多すぎて、目当てを探しにくい |
| ロゴとタブの絵を、アプリと同じ木にする（2026-12-15 まで） | アプリと文書を並べて開くと、見分けられない |
| アプリと同じ木を、色の地に白抜きにする | 形まで違う方が、見分けやすい |
| フクロウを、色の地に白抜きにする | 色は付けず、ほかのロゴと同じ 1 色にそろえる |

## 引き換え

- Zensical は新しい道具で、設定の書き方が変わるかもしれない。
- API 仕様のページは、ドキュメントサイトの検索に入らない。
- 検索は日本語の語でも引ける（試して確かめた）。検索の欄の表示（件数など）は、英語のまま。
- Redoc は、公開のサーバー（jsDelivr）から読み込む。
- コードツアーの説明は、人が書く文なので、コードの動きを変えたら手で直す。
- `backend/` を直すと、サイトも作り直される。ツアーが指すコードを消したり名前を変えたりすると、サイトの作成が失敗する。
- まとめたページは長くなる。右の目次の列は出さないので、見出しの多いタブ（テストなど）は、ページ内検索で探す。
- ブラウザのページ内検索は、開いているタブの中だけが対象になる（サイトの検索は全体）。
- 左の欄を畳む動きは、Zensical の標準にないので自作した。Zensical の版を上げたときは、確かめる。
- 左の欄を左端に置く指定は、テーマの CSS を上書きしている。Zensical の版を上げたときは、確かめる。
- ヘッダーの部品は、ページを開いたときに自作のスクリプトで左の欄に移す。Zensical の版を上げたときは、確かめる。部品が見つからないときは、ヘッダーのままになる。
- 読み込みが遅いと、開いた直後にヘッダーが一瞬出ることがある（スクリプトが動かないブラウザでは、ヘッダーのまま）。
- 絵がアプリと違うので、同じ製品だとは、絵だけでは分からない。名前と色でそろえる。
- タブと、タブに分ける前の `#…` の転送は自作した。Zensical の版を上げたときは、確かめる。
- API 仕様は、ページの中の枠に出すので、ダークモードでも白い。

## 作るときの決まり

- 作り方は `scripts/build-docs.py` の 1 か所に置く（見た目は `scripts/docs-site.css`、左の欄を畳む動きと、ヘッダーの部品を移す動きは `scripts/docs-sidebar.js`）。
- Zensical と Redoc は、版を固定する。Redoc は、中身が変わったら読み込まないようにする。
- `docs/` の元の文書は変えない。サイトにないもの（コードなど）へのリンクは、写しの中で GitHub の URL に書き換える。
- 左のメニューは、StoreChat の説明・ロードマップ・企画と要件・設計・コードツアー・検証の 6 項目。分類と折りたたみは使わない。中身の多い項目は、次の項のタブで分ける。同じページの文書は、見出しを 1 段下げてつなげる。
- ページの上のタブは、タブ 1 つが 1 ページ（`scripts/build-docs.py` の `TABS`）。分け方は次のとおり。
  - ロードマップ: 概要・Phase 1〜3・Phase 4〜6・品質ゲート
  - 企画と要件: 企画・PRD・機能・非機能・質問
  - 設計: 概要・画面・データ・API・判断
  - 検証: 実測・デザイン QA・テスト
- 1 つの文書を分けるときは、見出し 2 の単位で分け、どのタブにも入らない節があると、サイトの作成が失敗する。API 仕様は、タブの中にそのまま出す。タブに分ける前の `#…` は、今のタブへ移す。
- 何をつなげるかは、`scripts/build-docs.py` の `PAGES` と `TABS` に書く。文書を足すときは、そのどちらかに足す（どのページにも入っていないと、サイトの作成が失敗する。ADR は 1 本ずつ別のページ）。
- 並びは、説明の次にロードマップ（全体の地図）、あとはロードマップの Phase の順。
- サイトの最初のページは `docs/walkthrough.md` にする。まとめる前の URL（`/prd/`、GitHub の About が指す `/walkthrough/` など）は、まとめた先の見出しへ移す。
- 右の目次の列は、どのページにも出さない（`scripts/docs-site.css`）。
- 左のメニューは画面の左端に置き、本文は残りの幅の中央に、広げすぎない幅で置く（`scripts/docs-site.css`。広い画面だけ）。
- 広い画面では、ヘッダーを出さない。左の欄の上にロゴと題名・畳むボタン・検索、下に明暗の切り替えと GitHub のリンクを置く。畳んだ帯には、ロゴ・開くボタン・検索・明暗の切り替えを残す。狭い画面は、ヘッダーのまま。
- 左のメニューは、細い帯に畳める。広い画面だけで、初めは開いていて、畳んだかどうかはブラウザに覚える。狭い画面は、Zensical の引き出しのまま。
- 色は、アプリにそろえる。同じ製品の文書だと分かるようにするため。色は `scripts/docs-site.css` に書き写すので、アプリの色（`frontend/app/globals.css`）を変えたら、ここも直す。
- ロゴとタブの絵は、フクロウ（`scripts/docs-icon.svg`。1 色の線画で、ライトは濃い色、ダークは白）。アプリのガイドの絵と同じで、「説明する」の意味にする。絵は Solar Icons の owl-linear（CC BY 4.0）で、大きさ・線の太さ・ダークの色を変えた。API 仕様のページ（Redoc）も、タブの絵はこれ。
- 公開は GitHub Actions（`.github/workflows/docs.yml`）がする。動くのは、`docs/`・`openapi.yaml`・作り方のファイル（絵を含む）・`.tours/`・`backend/` が変わったときだけ。
- コードツアーが指す行は、行番号ではなく、行の中身（`pattern`）で決める。当たる行が 1 つに決まらないときは、ページを作らない。
- API の試し打ちは、API の `/docs` で行う（ADR-0022）。API 仕様のページから、リンクする。

## 出典

- [Zensical: メニューの設定](https://zensical.org/docs/setup/navigation/)、[検索](https://zensical.org/docs/setup/search/)、[図](https://zensical.org/docs/authoring/diagrams/)（公式）
- [Blume: 書き方（図は `.mdx` だけ）](https://useblume.dev/docs/content/syntax)（公式）
- [Material for MkDocs](https://squidfunk.github.io/mkdocs-material/)（公式。保守の期限）
- [Redoc](https://github.com/Redocly/redoc)（公式）
- [NN/g: 平らな階層と深い階層](https://www.nngroup.com/articles/flat-vs-deep-hierarchy/)（解説。長すぎる一覧も、深すぎる階層も使いにくい）
- [NN/g: タブの使い方](https://www.nngroup.com/articles/tabs-used-right/)（解説。区切りのはっきりした長い内容に向き、タブをまたいで見比べる内容には向かない。タブは少ないほどよく、名前は短く）
- [Apple: サイドバー](https://developer.apple.com/design/human-interface-guidelines/sidebars)（公式。隠せるようにし、初めからは隠さない）、[Docusaurus: 左の欄を隠す設定](https://docusaurus.io/docs/sidebar)（公式）
- ヘッダーを広い画面に出さず、部品を左の欄に置く例: [Fumadocs の文書の画面のヘッダー（狭い画面だけ）](https://github.com/fuma-nama/fumadocs/blob/dev/packages/radix-ui/src/layouts/docs/slots/header.tsx)、[左の欄](https://github.com/fuma-nama/fumadocs/blob/dev/packages/radix-ui/src/layouts/docs/slots/sidebar.tsx)（公式の公開ソース）
- 左の欄を画面の左端に置く例: [Starlight の画面の枠](https://github.com/withastro/starlight/blob/main/packages/starlight/src/components/PageFrame.astro)、[Docusaurus の左の欄](https://github.com/facebook/docusaurus/blob/main/packages/docusaurus-theme-classic/src/theme/DocRoot/Layout/Sidebar/styles.module.css)（公式の公開ソース）
- [GitHub: 自分のワークフローで GitHub Pages に公開する](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)（公式）
