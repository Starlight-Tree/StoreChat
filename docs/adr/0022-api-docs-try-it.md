# ADR-0022: API 自身が、試し打ちのできる API 仕様のページを出す

ステータス: Accepted ｜ 日付: 2026-12-12（2026-12-15 に、リンクを枠での表示に変更） ｜ テーマ: ドキュメントサイト ｜ 要件: N-05、N-07

## 決めたこと

読む人が、API 仕様を読みながら、その場で API を呼んで確かめられるページを作る。ページは、API 自身が返す（`GET /docs`）。表示には [Scalar](https://github.com/scalar/scalar) を使う。

- ページと仕様（`GET /openapi.json`）は、ログインしなくても開ける。
- 呼ぶときは、読む人が、ページの中で `POST /login` を試し、返ってきたトークンを入れる。アカウントは、README で公開しているデモ用のもの。
- 試せる口（エンドポイント。API の URL 1 つ）は、全部（`/chat` も含む）。呼んだ分は、利用上限（ADR-0009）に数え、上限で止まる。
- ドキュメントサイトの API リファレンス（Redoc。ADR-0018）は残し、最後のタブ「試し打ち」に、このページを枠で入れる。サイトを離れずに試せる。

## 理由

- 仕様を読むだけでなく、動かして確かめられるほうが、API の作りが伝わる。
- ページを API と同じ場所から出せば、ほかのサイトからの呼び出しを許す設定（CORS）が要らない。
- 枠に入れても、ページは API 自身が返すので、呼ぶ先は同じ場所のまま。CORS は要らない。
- API とデモ用アカウントは、もともと公開している（N-07、README）。このページで、呼べる人や範囲は広がらない。
- 費用のかかる `/chat` も、上限で止まる。上限の穴（同時に届いたときの超過、断った記録の増え方）は、先に直した（#46、#47）。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 各タブの上に、このページへのリンクの 1 行を置く（2026-12-15 まで） | 別のページへのリンクにすぎず、毎回タブの上を使う。読む人がサイトを離れる。本人が、枠の中で試せるほうがよいと指摘した |
| ドキュメントサイトの表示だけを Scalar に替える | 試し打ちができない。Redoc と比べて変わるのは、見た目だけ |
| ドキュメントサイトのページから、本番の API を呼ぶ | API に CORS の設定が要る。別のサイトのページから API を呼ぶ形を、新しく認めることになる |
| `/chat` だけを試し打ちから外す | Scalar には、口ごとに試し打ちを切る設定がない。口を隠す設定（`x-scalar-ignore`）では、本命の機能が文書から消える |
| 仕様を Go のコメントから作る部品に替える | 仕様は `openapi.yaml` を先に書く決まり（ADR-0004） |
| Swagger UI を使う | 同じことができる。Scalar は、テーマとダークモードを選べるので、画面の見た目（MixSim にそろえた配色）に合わせやすい |

## 引き換え

- ブラウザが API を直接呼ぶ所が、このページだけできる（ADR-0002 の例外）。試し打ちのトークンは、そのページを開いているブラウザが持つ。
- ページを開くたびに、Scalar を公開のサーバー（jsDelivr）から読み込む。
- 試し打ちの `/chat` も、デモ用アカウントの 1 日 100 回と、全体の 1 日 300 円に数えられる。試す人が多い日は、画面から質問できる回数が減る。
- API 仕様の入口が、ドキュメントサイトと API の 2 か所になる。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 口 | `GET /docs`（ページ）と `GET /openapi.json`（仕様）。どちらもログインなし。API の機能ではないので、`openapi.yaml` には載せない |
| 仕様の出どころ | `openapi.yaml` を、型を作るときに Go のプログラムへ埋め込む（oapi-codegen の `embedded-spec`）。別に写しを持たない |
| 呼ぶ先 | ページを開いた場所（API 自身）。仕様の `servers`（手元の URL）は使わない |
| Scalar の読み込み | 版を固定し、中身が変わったら読み込まない（SRI。ADR-0018 の Redoc と同じ） |
| Scalar の設定 | 開発者向けの帯、Scalar の AI に聞く機能、利用状況の送信は切る。トークンはブラウザに保存しない（既定のまま） |
| ADR-0002 との関係 | 例外は、このページだけ。画面のサーバーを通さずにブラウザが API を呼ぶ所を、ほかに作らない |
| ドキュメントサイト | API リファレンス（Redoc）の最後のタブ「試し打ち」に、このページを枠で入れる（`scripts/build-docs.py` の `TRY_URL`）。リンクの 1 行は置かない |

## 出典

- [Scalar](https://github.com/scalar/scalar)（公式。MIT ライセンス）
- [Scalar: Configuration](https://guides.scalar.com/scalar/scalar-api-references/configuration)（公式。試し打ちのボタンは、全体でだけ切れる。テーマとダークモード）
- [Scalar: OpenAPI の拡張](https://guides.scalar.com/scalar/scalar-api-references/openapi)（公式。`x-scalar-ignore` は口ごと隠す）
- [Scalar API Reference for Go](https://scalar.com/products/api-references/integrations/go)（公式。Go 向けの公式の部品はなく、HTML を返す形を案内している）
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)（公式。仕様の埋め込み）
- [MDN: サブリソース完全性](https://developer.mozilla.org/ja/docs/Web/Security/Subresource_Integrity)（読み込んだファイルの中身を確かめる仕組み）
