# ADR-0013: 「どう計算した？」は、直前の答えの条件を DB に残して、API が説明する

ステータス: Accepted ｜ 日付: 2026-12-11 ｜ テーマ: 会話の続き ｜ 要件: C-10、N-01

## 決めたこと

結果を出すたびに、その計算の条件を DB に残す。「どう計算した？」と聞かれたら、同じ会話のいちばん新しい条件を読んで返す。

```mermaid
sequenceDiagram
  participant B as 画面
  participant A as API（Go）
  participant D as DB
  B->>A: 月別の店舗売上を見せて
  A->>D: 答えの条件を残す
  A-->>B: 結果と、会話の番号
  B->>A: どう計算した？（会話の番号つき）
  A->>D: 本人の、この会話の、直前の条件を読む
  A-->>B: 条件・データがある期間・更新日
```

| 聞かれること | 返すもの |
|---|---|
| どう計算した？（結果を見たあと） | 指標・切り口・期間などの条件、データがある期間、データの更新日 |
| どう計算した？（まだ結果がない） | 先に質問してもらうように聞き返す |

## 理由

- 結果を作ったときの条件をそのまま出すので、説明と結果が食い違わない（N-01）。
- AI には「説明を聞かれた」と判断させるだけで、文は書かせない（[ADR-0008](0008-chat-model.md)）。会話の履歴を AI に渡さないので、費用も増えない。
- DB に残せば、API を再起動しても、複数台にしても読める。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| ブラウザが直前の条件を送り返す | 利用者が書き換えられる |
| API のメモリに持つ | 再起動で消える。複数台だと、別の台に届くと分からない |
| 会話の履歴を AI に渡して、説明させる | 実際の計算と違う説明が混ざりうる。費用も増える |

## 引き換え

- 質問ログの列が 2 つ増える。
- 画面を開き直すと、会話の番号がなくなる。左の一覧からその会話を開けば、続けて「どう計算した？」と聞ける（[ADR-0015](0015-conversation-history.md)）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 会話の番号 | UUID。最初の質問で API が作り、ブラウザが次の質問に付ける |
| 保存する場所 | `question_logs` の `conversation_id` と `basis`（jsonb） |
| 読める範囲 | ログインしている本人の、同じ会話だけ |
| 説明する対象 | その会話で、いちばん新しい結果。断りと聞き返しは飛ばす |
| AI の道具 | `explain_calculation`（引数なし） |

## 出典

- [Chatbot Message Persistence](https://ai-sdk.dev/docs/ai-sdk-ui/chatbot-message-persistence)（Vercel AI SDK の公式。会話はサーバー側に保存する）
- [Conversation state](https://developers.openai.com/api/docs/guides/conversation-state)（OpenAI の公式。サーバーで持つ方法と、毎回送る方法がある）
- [Working with the Messages API](https://platform.claude.com/docs/en/build-with-claude/working-with-messages)（Claude の公式。API は会話を覚えない）
