# ADR-0018: docs/ の文書と API 仕様を、Web サイトにして公開する

ステータス: Accepted ｜ 日付: 2026-12-12 ｜ テーマ: ドキュメントサイト

## 決めたこと

`docs/` の文書を、書き換えずに Web サイトにして公開する。API 仕様（`openapi.yaml`）も、同じサイトで読めるようにする。文書を `main` にプッシュすると、サイトも作り直される。

| 見るもの | 元のファイル | ページにする道具 |
|---|---|---|
| 文書 | `docs/` の Markdown | [Zensical](https://zensical.org/)（Markdown から Web サイトを作る） |
| API 仕様 | `openapi.yaml` | [Redoc](https://github.com/Redocly/redoc)（API 仕様を 1 ページで表示する） |

置き場所は、GitHub Pages。

## 理由

- 今の文書を書き換えずに出せる。試しに作って、HTML の表・Mermaid の図（14 枚）・文書どうしのリンク・日本語の見出しへのリンクが、そのまま使えた。
- 文書は、GitHub の画面でも、今までどおり読める。
- 費用がかからない。

## 選ばなかった案

| 案 | 選ばなかった理由 |
|---|---|
| [Blume](https://useblume.dev/) | API 仕様の表示が最初から付く。しかし、試しに作ると Mermaid の図がコードのまま出た（図が使えるのは [`.mdx` だけ](https://useblume.dev/docs/content/syntax)）。`.md` を `.mdx` に変えると、GitHub の画面では文書として表示されない。HTML の表の中のリンクも切れた |
| Material for MkDocs | 直すのは重大な不具合だけになり、[2027-05-05 で終わる](https://squidfunk.github.io/mkdocs-material/)。後継が Zensical |
| サイトを作らず、GitHub の画面で読む | API 仕様が、読める形にならない |

## 引き換え

- Zensical は新しい道具で、設定の書き方が変わるかもしれない。
- API 仕様のページは、ドキュメントサイトの検索に入らない。
- 検索は日本語の語でも引ける（試して確かめた）。検索の欄の表示（件数など）は、英語のまま。
- Redoc は、公開のサーバー（jsDelivr）から読み込む。

## 作るときの決まり

- 作り方は `scripts/build-docs.py` の 1 か所に置く。
- Zensical と Redoc は、版を固定する。Redoc は、中身が変わったら読み込まないようにする。
- `docs/` の元の文書は変えない。サイトにないもの（コードなど）へのリンクは、写しの中で GitHub の URL に書き換える。
- メニューと最初のページの一覧は、`README.ja.md` の「ドキュメント」の表から作る。文書を足すときは、その表に足す。
- 公開は GitHub Actions（`.github/workflows/docs.yml`）がする。動くのは、`docs/`・`openapi.yaml`・`README.ja.md`・作り方のファイルが変わったときだけ。
- API の試し打ちは、API の `/docs` で行う（ADR-0022）。API 仕様のページから、リンクする。

## 出典

- [Zensical: メニューの設定](https://zensical.org/docs/setup/navigation/)、[検索](https://zensical.org/docs/setup/search/)、[図](https://zensical.org/docs/authoring/diagrams/)（公式）
- [Blume: 書き方（図は `.mdx` だけ）](https://useblume.dev/docs/content/syntax)（公式）
- [Material for MkDocs](https://squidfunk.github.io/mkdocs-material/)（公式。保守の期限）
- [Redoc](https://github.com/Redocly/redoc)（公式）
- [GitHub: 自分のワークフローで GitHub Pages に公開する](https://docs.github.com/en/pages/getting-started-with-github-pages/using-custom-workflows-with-github-pages)（公式）
