# ADR-0036: 手元で動かすときは、質問の読み取りに Gemini の無料枠を使えるようにする

ステータス: Accepted ｜ 日付: 2026-12-14 ｜ テーマ: 手元の AI ｜ 要件: N-04

## 決めたこと

- 手元で画面を動かすとき（`scripts/dev.sh`）、Gemini の無料キーがあれば、質問の読み取りに Gemini を使う。無ければ、今までどおり偽の AI。
- 本番・テスト・evals は、Claude のまま。本番で Gemini を指定すると、API は起動しない。
- AI への指示文と道具の定義は、Claude と Gemini で同じものを使う。

## 理由

- 手元で自由に質問して試したい。費用はかけない（作者の決定: 手元の実 API は、Gemini の無料キーだけ）。
- 質問の読み取りは、interface（`chat.AI`・`chat.FollowUpAI`）の後ろにあるので、部品を 1 つ足せば差し替えられる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 中継（LiteLLM など）を挟み、Anthropic の呼び方のまま Gemini につなぐ | コードは変えずに済むが、キーを預ける部品が増える。LiteLLM は 2026 年に配布物の改ざんが起きた。道具の呼び出しが正しく変換されるかも未確認 |
| 手元用の Claude のキーを使う | 1 問約 3.2 円かかる |
| 偽の AI のままにする | 決まった質問にしか答えない |

## 引き換え

- 手元の答え方は、本番の確認にならない。正答率は、今までどおり Claude で測る。
- 無料枠に送った内容と応答は、Google が製品の改善に使い、人が読むことがある。手元のデータは架空。個人情報は打たない。
- 無料枠の回数の上限は Google Cloud のプロジェクト単位なので、同じキーを使うほかのアプリと分け合う。
- AI の部品が 2 つになり、道具を足すときは両方の変換を確かめる。
- 本番の API にも、使わない Gemini の SDK が入る。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場所 | `backend/internal/chat/gemini/`。指示文と道具の定義は `chat` の直下へ移す |
| 呼び方 | Google の公式の Go SDK（`google.golang.org/genai`）の Interactions API（公式が新しいプロジェクトに勧める形） |
| 会話の保存 | Google の側に残さない指定（`store=false`）を付ける |
| モデル | 既定は `gemini-3.5-flash-lite`。`GEMINI_MODEL` で替えられる。2026-12-14 に実機で 1 問ずつ試すと、これは 2 秒で集計を正しく選び、`gemini-3.8-flash` は混雑、`gemini-3.6-flash` は 20 秒で返らなかった |
| 切り替え | `AI_PROVIDER=gemini` を指定したときだけ。既定は Claude。本番（Cloud Run）での指定と、キーが無い指定は、起動を失敗させる |
| キー | `.env` の `GEMINI_API_KEY`。コンテナには `STORECHAT_GEMINI_API_KEY` の名前で入れ、`dev.sh` が API にだけ渡す |
| 呼び出し | 時間切れは 20 秒、やり直しは 1 回。道具の呼び出しが複数返ったら、最初の 1 つだけ使う。呼び出しが無ければ「できない」と返す |
| 費用の記録 | Gemini のモデルは 0 円で数える |
| 利用の上限 | `dev.sh` で Gemini か偽の AI を使うときは、1 日の上限（質問・費用・ガイド）を実質なしにする。有料の Claude のキーを使うときと本番は、今の上限のまま |
| テスト | 偽のサーバーで確かめる。指示文と道具を移す前後で、Claude に送る内容が変わらないことも確かめる |

## 出典

- [Gemini API: Interactions API](https://aistudio.google.com/docs/interactions-overview)
- [Gemini API: Pricing（無料枠のモデル）](https://aistudio.google.com/docs/pricing)
- [Gemini API: Function calling](https://aistudio.google.com/docs/function-calling)
- [Gemini API: Additional Terms of Service（2026-03-23 発効）](https://aistudio.google.com/docs/terms)
- [LiteLLM: Anthropic の形の口](https://docs.litellm.ai/docs/anthropic_unified/)
- [LiteLLM: Security Update, March 2026](https://docs.litellm.ai/blog/security-update-march-2026)
