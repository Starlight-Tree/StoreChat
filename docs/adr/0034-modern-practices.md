# ADR-0034: ログを構造化し、API の返事を契約から型で守り、機能ごとに AI への指示を置く

ステータス: Accepted（AI への指示のファイルは 0073 で置き換え） ｜ 日付: 2026-12-14 ｜ テーマ: 構成 ｜ 要件: なし（見通しと変更のしやすさ、運用）

## 決めたこと

| 項目 | 決め |
|---|---|
| ログ | 標準の `log/slog` で、1 行の JSON を出す。重大さ（`severity`）・メッセージ・経路・追跡の番号を持つ |
| API の返事 | `oapi-codegen` の `strict-server` で、操作ごとに返してよい返事の型を作る。`openapi.yaml` にない形の本文は、ビルドが通らない |
| AI への指示 | 各機能のフォルダに `AGENTS.md`（役割・使ってよい import・守ること・変える前に読む ADR）と、それを読み込む `CLAUDE.md` を置く |

- 要求ごとのログは、`internal/http` の 1 か所で出す。失敗の理由は、利用者には返さない。
- `CLAUDE.md` を添えるのは、上の階層に `CLAUDE.md` があると、Claude Code が、下の階層の `AGENTS.md` を直接は読まないため。
- 「AI への指示」のファイルは、[ADR-0073](0073-claude-md-only.md) で `CLAUDE.md` だけに置き換えた。置く場所（各機能のフォルダ）は変えない。

## 理由

- ログ: Cloud Run は、標準出力・標準エラー出力の 1 行の JSON を解析して、`severity` などに使う。文章のままだと段階がなく、エラーだけを絞れない（監視は ADR-0011）。`log/slog` は標準ライブラリで、追加の依存がない。
- 返事の型: 契約を先に書く進め方（スペック駆動）を、コンパイルで守れる。返事の漏れや、書き間違いが、テストの前に見つかる。
- `AGENTS.md`: 機能の境界を、AI が機能のファイルを触るときに、その場で渡せる。境界の検査（`internal/architecture`）が止めるより前に、守らせられる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| ログのライブラリを足す（zap・zerolog など） | 標準の `slog` で足りる。依存を増やさない |
| `/config` の「Project instructions」を `claude-md-and-agents-md` にする | 個人の設定にしか書けず（プロジェクトの設定ファイルでは無視される）、repo だけで再現できない |
| 返事の型を、手で守る | 今のまま。漏れは、テスト（E2E）で気づくだけ |
| 機能ごとの `AGENTS.md` を置かず、ルートに全部書く | 長くなり、機能を触らないときも読み込まれる |
| `sqlc`・OpenTelemetry | 今、困っている点がなく、効果を調べていない。入れない |

## 引き換え

- 返事の型: 型で縛れるのは、本文の形と、状態コードを決めた返事。各操作に「そのほかのエラー」（`default`）があるので、エラーの状態コードは、型では縛れない。
- 返事の型: 返事の `Content-Type` に、`charset=utf-8` が付かなくなる（`application/json`）。入口が返す本文の末尾には、改行が 1 つ付く。画面のサーバーは、状態コードと本文だけを中継し、JSON として読むので、影響しない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| AI への指示を置くフォルダ | `backend/internal/` の `access`・`analytics`・`forecast`・`usage`・`auth`・`chat`。`CLAUDE.md` は `@AGENTS.md` の 1 行だけ。機能を足すときの置き忘れは、`internal/architecture` のテストが止める |
| 本番のログの合格基準 | Cloud Logging で確かめる（2026-12-14 に確かめた。③ は起きていないので、テストまで）。① 起動の失敗・例外・5xx がない ② 要求の行に、パス・状態・かかった時間・`severity`・追跡の番号がある ③ AI や DB の失敗は `severity=ERROR` で出る（起きていなければ、テストで確かめた形まで） ④ 質問の全文・パスワード・トークン・接続情報が出ていない（AI が選んだ条件の中の商品名などは、[Design Doc](../design-doc.md) のとおり出る） |

## 出典

- [Write structured logs（Cloud Run 公式）](https://docs.cloud.google.com/run/docs/samples/cloudrun-manual-logging)（1 行の JSON で `severity` などを出す）
- [remko/cloudrun-slog](https://github.com/remko/cloudrun-slog)（`slog` の JSON ハンドラを Cloud Logging の形にする例。公式ではない）
- [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)（`strict-server`。v2.9.0 のソースで、設定項目とテンプレートの存在を確認した。「ビルドで漏れが見つかる」は、私の推測）
- [Claude Code のメモリ（公式）](https://code.claude.com/docs/en/memory)（サブフォルダの指示は、そのフォルダのファイルを読んだときに読み込まれる）
