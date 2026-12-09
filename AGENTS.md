# AGENTS.md

StoreChat（店舗分析チャット）で、AI が守る規則。理由は、`docs/adr/0001-development-approach.md`。

## 実装の前に読むもの

- `docs/adr/INDEX.md` から、関係する ADR
- `docs/requirements.md` の受入条件
- API 仕様（OpenAPI）

## TDD

- 1 サイクルは、テストリストの 1 件。Red → Green → 必要なら Refactor。
- テストを先に、別のコミットにする。Red を確かめてから、実装する。
- 全部のテストを先に書かず、1 件ずつ進める。

## してはいけないこと

- テストを変えて通さない。テストが間違っていると思うときは、変えずに、人に聞く。
- ADR にない決定を、黙って実装しない。別の選択肢があるときは、先に ADR を提案する。
- `docs/requirements.md` の「対象外」は、作らない。

## TDD にしないもの

- LLM の回答は、TDD にせず、evals で見る。

## フェーズの終わり

- ステップを ☑ にしたら、`python3 scripts/check-quality-gate.py` を実行する。コミットの前にも、自動で実行される（`.githooks/pre-commit`）。
- 失敗したら、品質ゲートの該当行の合格基準を確かめて報告する。判定（☐→☑）はユーザーが決める。AI は、判定を自分で ☑ にしない。
- 合格基準を満たさないときは、対応ステップを ☐ に戻す。
- 新しく clone したら、`git config core.hooksPath .githooks` を 1 回実行する。
