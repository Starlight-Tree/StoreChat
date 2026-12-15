# ADR-0018: docs/ の文書と API 仕様を、Web サイトにして公開する

ステータス: Accepted ｜ 日付: 2026-12-12（2026-12-15 に、メニュー・タブ・見た目の決まりを追加） ｜ テーマ: ドキュメントサイト

## 決めたこと

`docs/` の文書を、書き換えずに Web サイトにして、GitHub Pages で公開する。`main` にプッシュすると、サイトも作り直される。

| 見るもの | 元のファイル | ページにする道具 |
|---|---|---|
| 文書 | `docs/` の Markdown | [Zensical](https://zensical.org/)（Markdown から Web サイトを作る） |
| API リファレンス | `openapi.yaml` | [Redoc](https://github.com/Redocly/redoc)（API 仕様をページにする） |
| コードツアー | `.tours/chat-question.tour` と、それが指すコード | `scripts/build-docs.py` が Markdown にし、Zensical がページにする |

コードツアーは、チャットの質問が答えになるまでを、説明と実際のコードを並べて読むページ。

### メニューとタブ

サイトの名前は「Walkthrough」。左のメニューは 6 項目で、中身はページの上のタブで分ける。

| メニュー | タブ |
|---|---|
| StoreChat 概要 | 全体像・企画・動き方・判断と失敗・確かめ方と直し方・ロードマップ・開発フロー・品質ゲート |
| 要件と検証 | ペルソナ・PRD・機能一覧・質問カタログ・非機能要件・テストリスト・実測と評価 |
| アーキテクチャ | Design Doc・技術スタック・データ設計・ER 図・DB スキーマ・ディレクトリ構成・ADR |
| UI デザイン | 画面設計・モック・デザイン QA |
| API リファレンス | 概要（全 API の表）と、`openapi.yaml` のタグごと |
| コードツアー | 概要（流れの図と全ステップの表）と、ステップごと |

- メニューとタブの並びは、ロードマップの工程の順。
- タブの名前は、中の文書か節の名前にする。

### 見た目

- 色はアプリにそろえる。ロゴはフクロウにして、アプリと見分けられるようにする。
- 左の欄は画面の左端に置き、細い帯に畳める。広い画面では、ヘッダー・右の目次・フッターを出さない。
- ページの題名は、左のメニューに載るページでは見えなくする（HTML には残す）。ADR など、載らないページでは出す。
- 図は、クリックで全画面に開き、拡大と移動ができる。
- API リファレンスは、説明を左、コードを右に並べる。各操作の「この API を試す」は、API の `/docs` を開く（[ADR-0022](0022-api-docs-try-it.md)）。

## 理由

- 今の文書を書き換えずに出せる。HTML の表・Mermaid の図・日本語の見出しへのリンクが、そのまま使えた。GitHub の画面でも、今までどおり読める。
- 費用がかからない。
- メニューの項目が多いと、全部を開いて見る時間がない。長いページは、目当ての所を探しにくい。だから、項目を少なくし、中身をタブで分ける。
- 「何を作るか」（要件と検証）と「どう作るか」（アーキテクチャ）を分けるのは、[ADR-0017](0017-document-roles.md) と同じ。
- コードツアーは、読むたびに AI に頼まなくてよく、URL で人に見せられる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| [Blume](https://useblume.dev/) | Mermaid の図がコードのまま出る。`.mdx` に変えると、GitHub の画面で読めない |
| Material for MkDocs | [2027-05-05 で保守が終わる](https://squidfunk.github.io/mkdocs-material/)。後継が Zensical |
| サイトを作らず、GitHub の画面で読む | API 仕様が、読める形にならない |
| コードツアーを、VS Code の CodeTour だけで読む | VS Code と拡張機能が要る |
| コードの抜粋を、`docs/` に書き写す | コードを直すと、抜粋が古くなる |
| 文書 1 つを、メニューの 1 項目にする | 16 項目になる |
| 1 ページの中で、タブの中身を切り替える | ページ内リンクが、隠れた所を指すおそれがある |
| 企画・ロードマップ・検証を、独立したメニューにする | 企画とロードマップは、概要と役目が重なる。検証は、要件の番号で指すので、離すと行き来しにくい |
| ステージごとにタブを作る | 概要が 13 タブになり、1 行に収まらない |
| API リファレンスを、画面いっぱいに広げる | ほかのページと、タブの位置がずれる |

## 引き換え

- Zensical は新しい道具で、設定の書き方が変わるかもしれない。
- タブ・左の欄・図の窓は自作で、Zensical と Redoc の作りに頼る。版を上げるときに、動きを確かめる。
- API リファレンスは、サイトの検索に入らない。Redoc は、公開のサーバー（jsDelivr）から読み込む。
- ツアーが指すコードを消すか、名前を変えると、サイトの作成が失敗する。説明と注釈は、人が直す。
- 「ペルソナ」のタブには、ヒアリング記録と業務フローも入っている。名前からは分からない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 作り方 | `scripts/build-docs.py`。見た目は `scripts/docs-site.css`、動きは `scripts/docs-sidebar.js`。細かい値と理由は、各ファイルのコメントに書く |
| 文書を足すとき | `build-docs.py` の `PAGES` か `TABS` に足す。どこにも入っていない文書や節があると、サイトの作成が失敗する |
| 元の文書 | 変えない。コードなどへのリンクは、写しの中で GitHub の URL に書き換える |
| ページの URL | メニューやタブの名前を変えても、変えない |
| 道具の版 | Zensical と Redoc は固定する。Redoc は、中身が変わったら読み込まない |
| ツアーが指す行 | 行番号でなく、行の中身（`pattern`）で決める |
| アプリの色を変えたとき | `docs-site.css` の色も直す |
| 公開 | GitHub Actions（`.github/workflows/docs.yml`） |

## 出典

- [Zensical: メニューの設定](https://zensical.org/docs/setup/navigation/)、[図](https://zensical.org/docs/authoring/diagrams/)（公式）
- [Blume: 書き方（図は `.mdx` だけ）](https://useblume.dev/docs/content/syntax)（公式）
- [NN/g: 平らな階層と深い階層](https://www.nngroup.com/articles/flat-vs-deep-hierarchy/)、[タブの使い方](https://www.nngroup.com/articles/tabs-used-right/)（解説）
- [arc42 テンプレート](https://arc42.org/overview)（公式。アーキテクチャ文書の節）
- [GitHub: 自分のワークフローで GitHub Pages に公開する](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)（公式）
