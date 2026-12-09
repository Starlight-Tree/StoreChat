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
