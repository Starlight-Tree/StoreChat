# ADR-0054: 評価の実行と記録を MLflow にそろえる

ステータス: Accepted（2026-12-28 に、質問を 2 問ずつ同時に流す形に変更） ｜ 日付: 2026-12-22 ｜ テーマ: テスト方針 ｜ 要件: N-02

## 決めたこと

評価は 3 つあり、結果が別々の所に残っていた。MLflow（開発用のサーバー、記録は SQLite）に 1 つにまとめる。
段階を踏まず、3 つを一度に替える。

| 評価 | 前 | 後 |
|---|---|---|
| 質問の評価（N-01・N-02） | `evals/run.py` が結果を画面に出すだけ | `mlflow.genai.evaluate` で流し、実験 `storechat-questions` に残る。判定は `evals/judging.py`（関数を移しただけ）。基準は 90%（N-02） |
| 会話の探索（ADR-0039） | `evals/conversations/results/` の JSON と markdown（Git の外、手元の 1 回分） | 実験 `storechat-conversations`。1 回の実行 ＝ MLflow の 1 つの実行（項目ごとの数・判定・報告）。利用者役と審査役は、今のまま |
| 予測の方法の比較 | 引き継ぎ用の置き場の JSON を、手で文書に写す | 実験 `storechat-forecast`。データ × 方式ごとに 1 つの実行。`compare.py` は `evals/forecast/` に移す |
| 手元で動かすチャット（Go） | 質問ごとの記録は、DB のトークン数だけ | OpenTelemetry（OTLP/HTTP）で、質問 1 つを `chat.answer`、その中の AI を呼ぶ部分を `chat.choose`（モデル・トークン・選んだ道具）として送る。送り先の環境変数が無ければ何も送らない（本番はこれ）。手元は `eval "$(scripts/mlflow.sh env)"` で、実験 `storechat-chat` に送る |

- 数字は `evals/export.py` が `docs/eval-results.md` に書き出し、Git に入れる。MLflow の記録は Git の外にあるので、文書が正本になる。
- DB の `forecast_scores`（学習のときの精度）は、アプリの精度表示が使うので、置き換えない。
- サーバーは開発用だけ（`scripts/mlflow.sh`。画面は `http://localhost:5100`）。本番にも CI にも置かない。

## 理由

- 結果が散らばっていて、実行どうしを比べられなかった。質問の評価は画面に出して消え、会話の探索は手元の 1 回分だけ、予測の比較は Git に入っていない JSON だった。
- MLflow は、3.7.0 から、記録の保存先の既定が SQLite になった。サーバーを 1 本立てるだけで、実行の履歴・行ごとの採点の理由・比較の画面が使える（[MLflow 3.7.0](https://mlflow.org/releases/3.7.0/)）。
- 評価の流れの手本（評価データ → 採点器 → 実行 → 理由を読む → 直す → 同じ評価をもう一度）は、今の `evals/` がすでにやっている形。足りなかったのは、記録と比較の場所だった。
- 予測は、起点を複数にして平均を見る（起点が 1 つだと、外れ値や水準の変化で結果が変わる）のが、評価の作法（[Forecast Evaluation for Data Scientists](https://arxiv.org/pdf/2203.10716)）。実行ごとに起点の数を残すので、起点の数が違う方式（例: Chronos-3 は 2 起点、ほかは 6）を、取り違えて比べにくい。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 今の `evals/` に、記録の数行だけを足す（段階的に移す） | 全部を一度に替えると決めた |
| 審査役を、MLflow の組み込みの採点器に替える | 見送り。ADR-0039 の審査役は、仕様を渡し、項目ごとに別の呼び出しで、合格・不合格・不明を返す。替えると、人の判定との突き合わせをやり直すことになる。審査役は今のまま、記録だけを MLflow に移す |
| DVC | データは乱数の種で毎回同じものを作れる（ADR-0006）。データの版管理は要らない |
| Langfuse・Phoenix・Cloud Trace | 評価の実行・採点・比較の画面を 1 つにそろえる目的には、MLflow が足りる。トレースは OTLP/HTTP で送るので、送り先は環境変数で替えられる。替えるときは、別の ADR |
| 評価の道具を入れない（ADR-0039 の判断） | 「依存が増える」を理由に見送った。今回は、3 つの評価の記録をそろえる利点が、依存の重さを上回ると判断した |

## 引き換え

- 記録が Git の外（SQLite のファイル）に出る。`evals/export.py` で `docs/eval-results.md` に書き出し、差分を Git で見る。
- 依存が重い。評価用の venv（`/home/vscode/venv-mlflow`）は約 850 MB、87 パッケージ。開発コンテナだけで、本番の画像・`forecaster/`・Go のバックエンドには入れない。フル版の `mlflow` と軽い `mlflow-tracing` は、同じ環境に入れない（版の衝突の恐れ）。
- MLflow は版の変化が速い。3.7.0 で保存先の既定が変わった。版を固定し（`evals/requirements.txt`）、上げるときは `evals/tests/` と偽の API での 1 周で、判定が変わらないことを確かめる。
- 乗り換えにくくなる。質問の一覧（`cases.json`）と判定（`judging.py`）は、MLflow に依存しない形で持つ。
- `mlflow.genai.evaluate` は、始める前に、最初の 1 問を試しに送る既定がある。本物の API では 2 回分の費用になるので、止める（`MLFLOW_GENAI_EVAL_SKIP_TRACE_VALIDATION`）。質問は、決めたときは 1 問ずつ順に送った。2026-12-28 から、2 問ずつ同時に送る（下の「同時に流す数」）。
- 評価の期待の値には、`None` を入れられない。見本の無い質問は、期待の項目ごと書かない。
- SQLite の記録は、成果物を、実行した場所の `./mlruns` に置く。試験は、一時フォルダーに移ってから流す。サーバー経由では、サーバーの置き場に入る。
- 画面を手元のブラウザーで見るには、開発コンテナの作り直しが要る（ポート 5100 と名前付きボリュームを、`.devcontainer/docker-compose.yml` に足した）。作り直すと、コンテナの中の venv（`venv-forecaster-eval` など）は消える。
- 本番の Go のコードに、記録点が 2 つ（`chat.answer`・`chat.choose`）と、OpenTelemetry の依存（`otel`・`sdk`・`otlptracehttp`）が入る。送り先が無ければ、何も送らず、属性も作らない（`IsRecording` を見る）。属性の名前は OpenTelemetry の GenAI の決まり（まだ実験の段階）に合わせたので、版が変わったら見直す。質問の文は、送り先を決めた手元のトレースにだけ入る。
- 送り先を決めると、HTTP の呼び出しなど、OpenTelemetry の自動の記録も、別のトレースとして一緒に届く。
- 質問の評価は合否の基準がある（90%）。会話の探索は、今までどおり、合否の基準にしない（ADR-0039）。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | `evals/`（`judging.py`・`common.py`・`run.py`・`export.py`・`forecast/`・`conversations/`・`tests/`） |
| venv | `/home/vscode/venv-mlflow`。版は `evals/requirements.txt` で固定。`.devcontainer/post-create.sh` が作る |
| サーバー | `scripts/mlflow.sh start|stop|status`。記録は `/home/vscode/mlflow/mlflow.db`（名前付きボリューム） |
| 接続先 | 環境変数 `MLFLOW_TRACKING_URI`（既定 `http://127.0.0.1:5100`）。試験は SQLite のファイル |
| 実験 | `storechat-questions`・`storechat-conversations`・`storechat-forecast`・`storechat-chat`（Go のトレース） |
| トレース | 環境変数 `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`（無ければ送らない）と `OTEL_EXPORTER_OTLP_TRACES_HEADERS`。MLflow が受けるのは OTLP/HTTP だけ（3.6.0 以降）。`internal/telemetry` が決める |
| 試験 | `evals/tests/`。偽の API と偽の AI を使い、本物の AI は呼ばない |
| 鍵 | 今までどおり環境変数から読み、表示も保存もしない。MLflow に記録するのは、質問・答え・判定だけ |
| 文書 | `docs/eval-results.md`（手で直さない）。`scripts/evals.sh` と `evals/conversations/run.sh` の終わりで書き出す |

## 同時に流す数（2026-12-28 に変更）

質問の評価（`cases.json`・`followups.json`）は、2 問ずつ同時に流す。利用者を 2 人に分け、1 人が答えを待っている間は、その人で次の質問をしない。

- **1 人のまま同時に流せない理由:** 1 問ごとに、その人の覚えた設定を消してから聞く（[ADR-0077](0077-remembered-answers.md)）。同じ人で 2 問を同時に流すと、覚えさせている途中の設定を、もう 1 問が消す。
- **2 問にした理由:** 答えを待っている質問は、1 問を仮の 20 円で数える（[ADR-0009](0009-usage-limits.md)）。CI の費用の上限は 1 回 50 円（[ADR-0061](0061-question-evals-on-actions.md)）なので、4 問同時では、待っている 3 問の 60 円だけで上限に当たり、断られる。2 問なら 20 円で、上限を変えずに流せる。聞く問数は同じなので、費用は変わらない。
- **調べる答え（`explorations.json`・`adoptions.json`）は、1 問ずつのまま。** 1 問の中で、調べる AI に 2 回同時に聞いている（[ADR-0074](0074-explore-twice.md)）。採用できるのも、1 人目の利用者だけ（[ADR-0075](0075-adopted-queries.md)）。
- **引き換え:** 「答えが返るまでの秒」は、2 問を同時に流しているときの値になる。前の記録とは、条件が少し違う。

| 項目 | 決まり |
|---|---|
| 同時に流す数 | `evals/run.py` の `WORKERS`（2）。増やすときは、CI の費用の上限と一緒に決める |
| 利用者 | Auth エミュレーターの偽の Google アカウント。1 人目は今までと同じ `google-local@example.com`、2 人目は `google-eval-2@example.com`（初めてなら、API が作る） |

## 確かめたこと

- 質問の判定は、移す前の `run.py` と同じ答えを返す。本物の質問 49 件（`cases.json` 39・`followups.json` 10）を、偽の API で旧と新に流し、行ごとの合否・理由・終了コード・要約が、全部一致した。
- 質問は、ケースの数だけ送る（余分な 1 問を送らない）。偽の API の呼び出しの数で確かめた。
- 手元の API を MLflow につなぎ、`/chat` を 1 回呼んで、`chat.answer` → `chat.choose` → Claude の呼び出しの流れと、入力・出力が MLflow に届くことを確かめた（AI のキーなしの、失敗の流れ）。成功の流れの属性は、単体テスト（`internal/chat/trace_test.go`）で確かめた。Go のテストは全パッケージが通る。
- 予測の比較は、前に出した数字（3 年・6 起点の LightGBM 0.746 など）が、記録からも同じ値で出る。

## 出典

- [MLflow 3.7.0](https://mlflow.org/releases/3.7.0/)（保存先の既定が SQLite）
- [MLflow: Self-hosting](https://mlflow.org/docs/latest/self-hosting/)
- [MLflow: Ingest OpenTelemetry traces](https://www.mlflow.org/docs/latest/genai/tracing/opentelemetry/ingest/)（`/v1/traces`・OTLP/HTTP のみ・実験の番号のヘッダー）
- [MLflow: Production Tracing and Monitoring](https://mlflow.org/docs/latest/genai/tracing/prod-tracing/)（フル版と軽い版の使い分け）
- [Forecast Evaluation for Data Scientists: Common Pitfalls and Best Practices](https://arxiv.org/pdf/2203.10716)（起点を複数にする）
- [Demystifying evals for AI agents](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents)（Anthropic。ADR-0039 と同じ）
