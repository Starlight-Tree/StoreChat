# AGENTS.md

StoreChat（店舗分析チャット）で、AI が守る規則。理由は、`docs/adr/0001-development-approach.md`。

## 実装の前に読むもの

- `docs/design-doc.md`（どう作るか。失敗したときの動き、エラーの返し方）
- `docs/adr/README.md`（一覧）から、関係する ADR
- `docs/requirements.md` の受入条件
- `openapi.yaml`（API 仕様）
- `docs/test-list.md`（テストリスト）

## TDD

- テストリストの 1 件ずつ、Red → Green → 必要なら Refactor で進める。全部のテストを先に書かない。
- テストは、実装より先に、別のコミットにする。Red を確かめてから、実装する。
- LLM の回答は、TDD にせず、evals で見る。
- テストリストを変えたら、`python3 scripts/check-test-list.py` を実行する（機能と質問の全部にテストがあるか。MVP の印が要件定義と合うか）。コミットの前にも、自動で実行される。

## テストの実行

開発コンテナの中で実行する。

| コマンド | 内容 |
|---|---|
| `cd backend && go test ./...` | 単体テスト |
| `cd forecaster && ~/venv-forecaster/bin/python -m pytest` | 予測（Python）の単体テスト |
| `scripts/e2e.sh` | API（Hurl）と画面（Playwright）の E2E。AI は呼ばない |
| `scripts/evals.sh` | 本物の Claude API で、質問の読み取りを採点する（費用がかかる） |
| `evals/conversations/run.sh` | AI が演じる利用者と会話し、AI の審査役が判定する（Gemini の無料キー。合否の基準にしない。ADR-0039） |

## してはいけないこと

- テストを変えて通さない。テストが間違っていると思うときは、変えずに、人に聞く。
- ADR にない決定を、黙って実装しない。別の選択肢があるときは、先に ADR を提案する。
- `docs/prd.md` の「やらないこと」は、作らない。
- 機能どうしの import は、`docs/adr/0032-feature-modules.md` の規則に従う。`cd backend && go test ./internal/architecture` が確かめる。

## 書く言葉

- コミット・Issue・PR は英語。`docs/` の文書は日本語。

## 品質ゲート

- ステップを ☑ にしたら、`python3 scripts/check-quality-gate.py` を実行する。コミットの前にも、自動で実行される（`.githooks/pre-commit`）。
- 失敗したら、品質ゲートの該当行の合格基準を確かめて報告する。合格基準を満たさないときは、対応ステップを ☐ に戻す。
- 判定（☐→☑）は、人が決める。AI は、自分で ☑ にしない。
- 新しく clone したら、`git config core.hooksPath .githooks` を 1 回実行する。
