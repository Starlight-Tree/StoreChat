# ADR-0060: 予測の方法の比較は、GitHub Actions で流す。記録と書き出しは、今までどおり手元

ステータス: Proposed ｜ 日付: 2026-12-23 ｜ テーマ: テスト方針 ｜ 要件: D-05

## 決めたこと

予測の方法の比較（`evals/forecast/compare.py`）は、手元の開発コンテナでなく、GitHub Actions のワークフロー `forecast-eval.yml` で流す。手で始めたときだけ動く。

| 手順 | 場所 | 中身 |
|---|---|---|
| データを作る | GitHub Actions | seed を DB に入れて集計し、`export.py` で npz に取り出す（`scripts/dev.sh` と同じ順） |
| 比べる | GitHub Actions | 方式 × 起点ごとに 1 つのジョブにして、同時に流す |
| まとめる | GitHub Actions | 結果を 1 つの JSON にし、データと一緒に成果物 `forecast-results` に残す。RMSSE の表を、実行の要約に出す |
| 記録・書き出し | 手元 | 成果物を落とし、`log_results.py` で MLflow に記録し、`evals/export.py` で `docs/eval-results.md` に書き出す |

MLflow のサーバーは、今までどおり手元だけ（[ADR-0054](0054-mlflow-evals.md)）。

## 理由

- **[ADR-0056](0056-improvement-cycle.md) の「見直す条件」の 1 つ目が起きた。** 2026-12-23 の取り直し（[ADR-0058](0058-realistic-seed.md) の seed）は、SARIMA・混ぜ合わせ・TimesFM・天気で 4 時間近くかかった。その間に Mac が 2 回眠り、合わせて約 30 分止まった（蓋を閉じた、バッテリーで放っておいた）。`caffeinate -s` は電源につないでいるときしか効かず、蓋を閉じると止まる。眠りをまたいだ実行は、秒も正しく残らなかった（TimesFM の起点 1040 が 22,350 秒と記録され、流し直した）。
- **無料で、使える量に上限がない。** この repo は公開なので、GitHub の標準の機械（4 vCPU・16 GB）は無料で、使える量に上限がない。1 つのジョブは 6 時間まで、1 回の組み合わせは 256 ジョブまで（出典）。SARIMA の 1 起点（手元で 17〜26 分）も収まる。
- **方式 × 起点を別々のジョブにすると、同時に流れる。** 全体の時間は、いちばん長い 1 本で決まる。1 台の機械は手元（8 コア）より小さいが、並べる数で上回る。
- **データを渡さなくてよい。** データは乱数の種で毎回同じものを作れる（[ADR-0006](0006-synthetic-data.md)）。ワークフローがコミットから作り直すので、どのデータで測ったかを取り違えない。データの SHA-256 は、今までどおり MLflow に残る（`log_results.py`）。
- **ADR-0056 が挙げた、クラウドの部品が増える心配が当たらない。** クラウドの MLflow・非公開の Cloud Run への認証・Terraform は要らない。GitHub Actions は、CI と配備ですでに使っている。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Cloud Run ジョブ（GCP） | GPU も使えるが、評価用のコンテナイメージを作って置く手間と、課金の管理が増える。比べる方式の主役は LightGBM で、GPU が要らない |
| Colab | 基盤モデルは GPU で速いが、枠が保証されず、セッションが切れる（ADR-0056 と同じ） |
| Modal などの GPU のサービス | アカウントが増える。GPU が要らないので、利点が小さい |
| 手元のまま、`caffeinate` で眠りを止める | 電源と、蓋を開けたままが要る。数時間、Mac を持ち歩けない形も変わらない |
| MLflow のサーバーも CI に置く | ADR-0054 のとおり、サーバーは開発用だけ。結果を手元に戻して記録するほうが、今の記録の続きになる |

## 引き換え

- 機械が変わるので、`docs/eval-results.md` の「秒」の列は、手元で測った値と比べられない。秒は、同じ場所で測った値どうしで比べる。
- RMSSE などの精度は、同じデータ・同じ版なら、手元と同じになる（LightGBM は `deterministic`。乱数の種も固定）。最初の 1 回で照合した（下の「確かめたこと」）。
- 評価用の版（`evals/forecast/requirements.txt`）は、手元の venv を写したもので、作り直しでは確かめていなかった。ワークフローは毎回これで作り直すので、版の固定の確かめにもなる。
- 実行のログと成果物は公開される。データは合成で、比べる道具は秘密を使わないので、出て困るものはない。本物の AI を呼ぶ評価（`scripts/evals.sh`）と、会話の探索は、手元のまま。
- ジョブごとに、評価用のパッケージ（torch を含む）を入れ直す。pip の置き場と、基盤モデルの重みは、キャッシュする。
- 混ぜ合わせ（`lgbm_chronos2`）とカテゴリ別の RMSSE（`rmsse_by_category`）は、`compare.py` に入れ、このワークフローで流す。手元に残るのは、Chronos-2 に気温を渡す参考の測定（[ADR-0057](0057-weather.md)。最初の測り方だけ）と、改良のサイクル（ADR-0056）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| ワークフロー | `.github/workflows/forecast-eval.yml`。手で始めたときだけ（`workflow_dispatch`）。権限は読み取りだけ。秘密は使わない |
| 入力 | `methods`（`compare.py` の方式の名前）と `origins`（起点）。どちらもカンマ区切りで、形を確かめてから使う。既定は、ADR-0055 の方式から SARIMA を除いたものと、6 起点 |
| 始め方 | ホストで `gh workflow run forecast-eval.yml -f methods=... -f origins=...` |
| 取り込み | ホストで `gh run download <実行の番号> -n forecast-results -D evals/forecast/ci/<実行の番号>`。開発コンテナで `log_results.py evals/forecast/ci/<番号>/results.json --dataset <データの名前> --context 1024 --data evals/forecast/ci/<番号>/data.npz`、続けて `evals/export.py` |
| 発注点のカバー率 | 毎回、比べのジョブと並んで 1 つ動く（`coverage.py`。起点は `origins`）。予測は LightGBM だけなので、`forecaster/requirements.txt` の版で流す。成果物は `reorder-coverage`（`gh run download <番号> -n reorder-coverage -D evals/forecast/ci/<番号>`） |
| 置き場 | `evals/forecast/ci/` は Git に入れない |
| 版 | Python 3.13。比べる側は `evals/forecast/requirements.txt`、データを作る側は `forecaster/requirements.txt`。Go などは、開発コンテナと同じ nix（[ADR-0050](0050-nix-tools.md)） |

## 確かめたこと（2026-12-23）

最初の 1 回（実行 `51259763813`。方式 `naive7,lgbm` × 起点 1068）を、手元の結果と照合した。

| 項目 | 結果 |
|---|---|
| データ | 手元の npz（ADR-0058 の seed）と、ファイルの SHA-256 が同じ |
| 精度 | RMSSE は全桁が一致（lgbm 0.78616・naive7 1.15873）。WAPE・偏りは、1e-16 の程度の差だけ |
| 所要 | 全体で約 6 分。データを作る 4 分、比べる 1.5 分（パッケージの入れ直しを含む）、まとめる 10 秒 |
| 秒 | LightGBM は 1 起点 20.4 秒（手元は 38.7 秒）。上の「引き換え」のとおり、手元の秒とは比べない |

その後、ADR-0055 の方式（基盤モデル・ETS・MSTL・SARIMA）と、気温の方式（ADR-0057）も流した（実行 `51282218596`・`51287267867`）。

混ぜ合わせとカテゴリ別を `compare.py` に入れたあとの実行（`51315498116`。`naive364,lgbm,lgbm_year,lgbm_chronos2` × 6 起点）も、手元の測定と照合した。

| 項目 | 結果 |
|---|---|
| カテゴリ別の RMSSE | 手元の値との差は、最大 6e-14 |
| 混ぜ合わせの RMSSE | 差は、最大 6e-9（Chronos-2 の計算の、機械による差）。選ばれる割合（1 割）と、確認用の起点の結果（0.777。lgbm は 0.776）は同じ |
| データ | SHA-256 が、前の実行と同じ |

## 出典

- [GitHub Docs: Supported runners and hardware resources](https://docs.github.com/en/actions/reference/runners/github-hosted-runners)（標準の機械は 4 vCPU・16 GB。公開 repo では無料で、使える量に上限がない）
- [GitHub Docs: Actions limits](https://docs.github.com/en/actions/reference/limits)（1 ジョブは 6 時間まで。組み合わせは 1 回 256 ジョブまで）
- [GitHub-hosted runners: Double the power for open source](https://github.blog/2024-01-17-github-hosted-runners-double-the-power-for-open-source/)（公開 repo の標準の機械が 4 vCPU になった）
