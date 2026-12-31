# ADR-0012: 予測は Python の LightGBM でまとめて作り、API は DB から読んで返す

ステータス: Accepted（本番の予測を作る方法は [ADR-0089](0089-forecast-after-batch.md)、先の日の祝日の扱いは [ADR-0090](0090-daily-synthetic-data.md) で替えた） ｜ 日付: 2026-12-11 ｜ テーマ: 予測の方法 ｜ 要件: D-05、C-13

## 決めたこと

予測は、質問のたびに作らず、Python のプログラムがまとめて作って DB に入れる。API は、入っている予測を読んで返す。

```mermaid
flowchart LR
  S[("DB の売上")] --> P["予測のプログラム<br/>Python・LightGBM"]
  P --> F[("予測と<br/>当たり具合")]
  F --> A["API（Go）"]
```

| 聞かれること | 返すもの |
|---|---|
| 牛乳 1L の、これから 4 週間の予測は？ | 1 日ごとの販売数の予測（28 日分）と、直近 28 日の実績 |
| 予測は、どのくらい当たる？ | 当たり具合の数字と、ベースライン（7 日前の値をそのまま使う予測）との比較 |

当たり具合は、最後の 28 日を隠して予測し、実際の数と比べて出す。数字は RMSSE（誤差を、前の日の値をそのまま使ったときの誤差で割った数。小さいほど当たる）。結果は [予測の評価](../nfr-measurement.md#予測の評価)。

発注点に使う日ごとの 95% 点も、同じプログラムが同じ入力で作り、予測と同じ行に入れる（[ADR-0064](0064-reorder-quantile.md)）。

## 理由

- 小売の販売数の予測コンテスト（M5）では、上位の多くが LightGBM を使った。
- 販売数は 0 の日が多い。そういう数に向く計算の仕方（Tweedie）を LightGBM は持っていて、M5 の優勝者も使った。
- 先に作っておけば、質問にすぐ返せる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Go で指数平滑（最近の値ほど重く見る平均）を書く | 1 つの商品の過去だけを見る。LightGBM は、全部の商品と店舗をまとめて学べる |
| 質問のたびに学習して予測する | 学習に時間がかかり、10 秒以内（N-03）に返せない |
| M5 の優勝者と同じ構成（220 個のモデル） | 作るのも動かすのも重い |

## 引き換え

- Python の実行環境が 1 つ増える。本番の予測は、手元のコマンドで作る。（[ADR-0089](0089-forecast-after-batch.md) から、夜の集計のあとにジョブが作る）
- 売上のデータが増えたら、予測を作り直す必要がある。
- 販促の予定は使わない。DB に、先の日の販促の予定がないため。
- 祝日は、学習には使う。予測する先の日の祝日は DB にないので、祝日でない日として予測する。（[ADR-0090](0090-daily-synthetic-data.md) から、2027 年末までの祝日が DB にあり、先の日の祝日も使う）

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 場所 | `forecaster/` |
| 本番で作る方法 | Cloud Run のジョブ `storechat-forecast` が、夜の集計のあとに作る（[ADR-0089](0089-forecast-after-batch.md)） |
| 予測するもの | 商品×店舗の日ごとの販売数。28 日先まで |
| 使う情報 | 曜日・月・日・祝日、店舗・商品・カテゴリ、28 日以上前の販売数 |
| ベースライン | 季節ナイーブ（直前の 1 週間の同じ曜日の値） |
| RMSSE の分母 | 前の日との差の 2 乗の平均。最初に売れた日より後で計算する（M5 と同じ） |
| 当たり具合の単位 | 商品ごと（全店舗の合計で比べる） |
| 結果の保存 | `forecast_runs`・`forecasts`・`forecast_scores` |
| 同じ結果にする | 乱数の種を固定し、LightGBM の `deterministic` を使う |

## 出典

- [M5 Accuracy competition: Results, findings and conclusions](https://statmodeling.stat.columbia.edu/wp-content/uploads/2021/10/M5_accuracy_competition.pdf)（原典。上位の手法と、RMSSE の定義）
- [Forecasting: Principles and Practice, Some simple forecasting methods](https://otexts.com/fpp3/simple-methods.html)（教科書。季節ナイーブを比較の基準にする）
- [LightGBM: Parameters](https://lightgbm.readthedocs.io/en/latest/Parameters.html)（公式。`tweedie`、`deterministic`）
