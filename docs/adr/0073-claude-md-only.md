# ADR-0073: AI への指示は、CLAUDE.md だけに書く

ステータス: Accepted ｜ 日付: 2026-12-27 ｜ テーマ: 構成 ｜ 要件: なし（見通しと変更のしやすさ）

## 決めたこと

AI への指示は、`CLAUDE.md` に直接書く。`AGENTS.md` と、それを読み込む 1 行の `CLAUDE.md` の組は、やめる。[ADR-0034](0034-modern-practices.md) の「AI への指示」のファイルを置き換える。ログと、API の返事の型の決めは変えない。

| 項目 | 決め |
|---|---|
| ファイル | `CLAUDE.md` の 1 つ。中身は、今の `AGENTS.md` をそのまま移す |
| 置く場所 | ルートと、`backend/internal/` の各機能のフォルダ（変えない） |
| 書き方 | 英語で、1 ファイル 150 行以内（変えない） |
| `frontend/AGENTS.md` | そのまま残す。Next.js が書くファイルで、消しても `next dev` が作り直す。手で書く指示は置かない |

## 理由

- 使う AI の道具は、Claude Code だけ。`AGENTS.md` を読むほかの道具に、合わせる必要がない。
- 手で書くファイルが、18 個から 9 個に減る。`CLAUDE.md` を開けば、指示がそのまま読める。
- 読み込むだけの `CLAUDE.md` を添え忘れると、その階層の `AGENTS.md` は読まれない（ADR-0034）。直接書けば、添え忘れが起きない。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| `AGENTS.md` と、1 行の `CLAUDE.md` の組のまま（ADR-0034） | ファイルが 2 倍ある。Claude Code しか使わないので、分けておく利点がない |
| `AGENTS.md` だけにして、`CLAUDE.md` を置かない | Claude Code は、`CLAUDE.md` が無ければ `AGENTS.md` を読む（2026-12-26 に、版 2.1.358 で試した）。ただし、どこかに `CLAUDE.md` を足すと、`AGENTS.md` が黙って読まれなくなる |

## 引き換え

- `AGENTS.md` を読むほかの道具を使うことになったら、その道具のためのファイルを足す必要がある。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き忘れの検査 | `internal/architecture` のテストが、各機能のフォルダについて、`CLAUDE.md` があること、中身が `@AGENTS.md` の 1 行でないこと、`AGENTS.md` が無いことを確かめる |

## 出典

- [Claude Code のメモリ（公式）](https://code.claude.com/docs/en/memory)（サブフォルダの指示は、そのフォルダのファイルを読んだときに読み込まれる）
