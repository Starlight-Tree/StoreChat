# ADR-0038: チャットのモデルを Claude Haiku 5.5 にする

ステータス: Accepted ｜ 日付: 2026-12-14 ｜ テーマ: AI の使い方 ｜ 要件: N-02、N-03、N-04

## 決めたこと

本番で使うモデルは Claude Haiku 5.5（`claude-haiku-5-5`）。[ADR-0008](0008-chat-model.md) の「モデルは Claude Opus 5.5」を置き換える。AI には使う集計を選ばせるだけ、という決めは変えない。

| 項目 | 決め |
|---|---|
| 既定のモデル | `claude-haiku-5-5`（`claude.DefaultModel` と、Terraform の `anthropic_model`） |
| モデルの変更 | 環境変数 `ANTHROPIC_MODEL`（変えない） |
| 考える深さ | `effort` は `low`（変えない） |
| 安全の判定で断られたとき | Haiku には代わりのモデルの指定を付けず、そのまま断りを返す |
| 利用の上限 | 1 人 1 日の回数と、全体の費用の上限は変えない（[ADR-0009](0009-usage-limits.md)） |

## 理由

- evals の 39 問と、続きの質問の 10 本が、どちらも全問合格した（2026-12-14。合格の基準は 90%）。いちばん遅い回答は 5.8 秒。
- evals の 1 問の費用の記録は、約 0.08 円。公開後の実測は、Opus 5.5 で 1 問 約 2.3 円だった（[非機能要件の実測](../nfr-measurement.md)）。
- AI は区分と引数を選ぶだけで、返す文と数字は API が作る。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Claude Opus 5.5 のまま | evals を通るのに必要ではなく、単価が 40 倍 |
| Claude Sonnet 5.5 | 試していない。単価が 20 倍で、Haiku が全問通った |

## 引き換え

- 安全の判定で断られたときに、代わりのモデルが答えることがなくなる。
- evals にない聞き方では、取り違えが増えるかもしれない。質問ログと、会話の調べで見る。
- 呼び出し中と失敗のときに仮に数える費用（20 円・3 円）は、高いモデルで見積もった値のまま。多めに数える向きなので、上限は超えない。

## 出典

- [Claude のモデル一覧と料金](https://platform.claude.com/docs/en/about-claude/models/overview)（公式）
- [Choosing a model](https://platform.claude.com/docs/en/about-claude/models/choosing-a-model)（公式）
