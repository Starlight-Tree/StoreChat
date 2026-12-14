# chat: 質問とガイド

質問に、AI に集計を選ばせて答える。ガイドは、AI を呼ばずに答える。

| フォルダ | 中身 |
|---|---|
| ここ（ルート） | 質問とガイドの流れ、断りと聞き返し |
| `claude/` | Claude API の呼び出し |
| `gemini/` | Gemini API の呼び出し（手元だけ） |
| `http/` | `/chat`・`/guide`・`/catalog`・`/conversations` の入口 |

## import

- ほかの機能は、`access`・`analytics`・`forecast`・`usage` のルートを使える。
- ルートは、子フォルダを使わない。子フォルダは、ほかの子フォルダを使わない。
- `http/api` と `httpkit` を使うのは、`http/` だけ。
- 確かめる: `cd backend && go test ./internal/architecture`（規則の全文は ADR-0032・0033）

## 守ること

- AI には、使う集計を選ばせるだけにする。数字は作らせない。AI が書いた文は、返さない。
- テストは、本物の AI を呼ばない。`scripts/evals.sh` は費用がかかるので、人に確かめてから流す。
- 入口（`http/`）は、`openapi.yaml` から作った返事の型を返し、最初に `httpkit.RequestContext` で要求の `context` を取り出す。想定外の失敗は `error` のまま返す（500 になり、理由はログにだけ出る）。

## 変える前に読む

- [ADR-0008](../../../docs/adr/0008-chat-model.md) AI には使う集計を選ばせるだけにする
- [ADR-0038](../../../docs/adr/0038-chat-model-haiku.md) チャットのモデルは Claude Haiku 5.5 にする
- [ADR-0013](../../../docs/adr/0013-conversation.md) 「どう計算した？」は、直前の答えの条件を DB に残して、API が説明する
- [ADR-0019](../../../docs/adr/0019-guide-mode.md) ガイドは、選んだ条件から AI を呼ばずに結果を返し、利用上限に数えない
- [ADR-0021](../../../docs/adr/0021-named-filter.md) 質問が名指しした店舗・地域・カテゴリで絞れない集計は、答えずに断る
- [ADR-0027](../../../docs/adr/0027-follow-up-context.md) 続きの質問には、直前の質問と選んだ集計を AI に渡して、変えたところだけ差し替えさせる
- [ADR-0036](../../../docs/adr/0036-gemini-local.md) 手元では Gemini の無料枠も使える。指示文と道具の定義（`prompt.go`・`tools.go`）は、Claude と同じもの
