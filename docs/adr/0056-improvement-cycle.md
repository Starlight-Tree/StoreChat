# ADR-0056: 評価と改良のサイクルを、手元の開発コンテナで自動で回す。規則（採否・確認用・上限）を先に決め、クラウドは必要になってから足す

ステータス: Proposed ｜ 日付: 2026-12-23 ｜ テーマ: テスト方針 ｜ 要件: N-02・D-05

## 決めたこと

予測とチャットの改良を、手で 1 回ずつ測るのでなく、決まった規則で何度も自動で回す。
実行は開発コンテナ、記録は手元の MLflow（ADR-0054 のまま）。クラウド（Cloud Run ジョブ・クラウドの MLflow・GPU）は、いま作らない。

| サイクル | 何を変えるか | 計算 |
|---|---|---|
| 予測の改良 | LightGBM の特徴量・パラメータ、気温などの外部情報（ADR-0012） | CPU。1 起点が約 43 秒、6 起点の評価で約 4 分 |
| チャットの改良 | 質問の解釈（プロンプト・道具の定義）。評価は質問 39 件（N-02）と会話の探索（ADR-0039） | 外部 API を呼ぶだけ |
| 基盤モデルの試行 | Chronos など | 回さない。ゼロショットの Chronos は LightGBM より悪かった（RMSSE 0.854 対 0.746。ADR-0055） |

部品は 3 つ。

1. **実行役: `evals/cycle/`。** 1 回の実験は、変更案 → 探索用の評価 → MLflow に記録 → 採否の規則で、残すか戻す。変更案は、使い捨ての作業コピー（`git worktree`）で試す。main の作業コピーは触らない。
2. **採否の規則。** 探索用の評価で決める。確認用の評価は、人が採用を決めるときだけ見る。
3. **安全装置。** 費用の上限・鍵の分離・採点の定義を書き換えさせない。

作る順は、動く最小のものから。

1. 採否の規則と、確認用の評価の分け方を決める（コードの前に）。
2. 実行役を作り、手動で 1 周回す。1 回の実費（Claude・Gemini）を測り、上限を決める。
3. 夜通し回す。始めるのは人（承認を取る）。

## 理由

- **手元で足りる。** LightGBM は CPU で 1 起点が約 43 秒、チャットの評価は API を呼ぶだけで、開発コンテナ（8 コア）で回る。クラウドに置く理由（下の「見直す条件」）が、まだ起きていない。
- **回す型は、評価の結果を見て採否を決めるもの。** コードを書き換え、短い時間で評価し、良ければ残し、悪ければ戻して記録する。1 回 5 分の固定で、一晩に約 100 回回る例がある（[freeCodeCamp](https://www.freecodecamp.org/news/build-an-ai-agent-that-runs-its-own-llm-experiments-with-autoresearch/)・[DataCamp](https://www.datacamp.com/tutorial/guide-to-autoresearch)。どちらも解説記事）。
- **プロンプトは、評価の結果から自動で磨く手法がある。** GEPA は、評価者の診断の文を、勾配の代わりに使う（[論文](https://arxiv.org/abs/2507.19457)。ICLR 2026）。チャットの改良ループを丸ごと扱った出典は、見つからなかった。使うかは別の判断にする。
- **同じ評価データで何百回も採否を決めると、そのデータにだけ効く変更を拾う。** 適応的に選ぶほど、評価データの数字が信用できなくなる（[The reusable holdout](https://research.google/blog/the-reusable-holdout-preserving-validity-in-adaptive-data-analysis/)）。確認用の評価を分けて持つ。
- **Claude の API 残高は、本番のチャットと MixSim と共用。** 自動で回すと、本番の分まで使い切るおそれがある。サイクル専用の鍵と上限が要る。
- **クラウドに置くと、部品が一度に増える。** クラウドの MLflow の固定費、非公開の Cloud Run への認証、GPU の割り当て、Terraform の追加。どれも未確認で、いまの目的（規則を決めて回す）には要らない。

## 見直す条件

次のどれかが起きたら、別の ADR で、クラウドを足す。

- Mac が眠って、サイクルが止まる。`caffeinate` で眠りを止めても足りない。
- 8 コアでは、並列が足りない。
- GPU が要る。次のどちらかが測れたとき。
  - 気温ありの Chronos-2（ADR-0055 の続きの測定）が、LightGBM との差を縮めた。
  - LightGBM と Chronos を混ぜた予測が、LightGBM だけより良かった（未測定。CPU で測れる）。

そのときの材料（2026-12-23 に調べた）:

- Cloud Run ジョブは、最低 1 分・インスタンスの全期間で課金される。1 回の起動に、複数の実験をまとめる。CPU は東京（Tier 1。無料枠は月 240,000 vCPU 秒・450,000 GiB 秒。請求先アカウント単位）。
- L4 の GPU は東京に無い。シンガポール（Tier 2）などに置く。L4 は 1 秒 $0.0001867（約 $0.67/時）（[Cloud Run の料金](https://cloud.google.com/run/pricing)・[ジョブの GPU](https://docs.cloud.google.com/run/docs/configuring/jobs/gpu)）。ジョブの GPU の提供の段階と、割り当ては、未確認。
- クラウドの MLflow は、公式の手順がある（Cloud Run＋Cloud SQL＋GCS。[MLflow: GCP へのデプロイ](https://mlflow.org/docs/latest/self-hosting/deploy-to-cloud/gcp/)）。ADR-0054 の「本番にも CI にも置かない」を、アプリの本番には置かない、に狭める必要がある。
- 1 回きりの GPU の測定なら、Modal の無料枠（Starter は月 $30。L4 が 1 秒 $0.000206）でも足りる（[料金](https://modal.com/pricing)）。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| Cloud Run ジョブ＋クラウドの MLflow | 上のとおり、いまは要らない。条件が起きたら足す |
| LightGBM もチャットの評価も含め、全部を GPU で回す | LightGBM の公式ガイドは、小さなデータでは GPU への転送の手間が勝ち、CPU より遅いことがあると書いている（[GPU のガイド](https://lightgbm.readthedocs.io/en/latest/GPU-Performance.html)。ベンチマークは古いハードウェア）。チャットの評価は API を呼ぶだけで、GPU が働く場所が無い。小売の比較でも、木のモデルが基盤モデルより上だった（[arXiv 2610.25170](https://arxiv.org/pdf/2610.25170)） |
| Modal・Vertex AI・Colab | GPU が要らないので、要らない。Colab は枠が保証されず、自動に向かない |
| 良かった変更を自動で main に入れる | しない。採用は人が決める（AGENTS.md の「ADR の無い決定をしない」） |
| 評価データを 1 つのまま、何百回も回す | そのデータにだけ効く変更を拾う（理由の 4 つ目）。確認用を分ける |

## 引き換え

- **Mac が眠ると、サイクルが止まる。** 2026-12-22 夜の評価で、1 起点が通常 40 秒のところ 1742 秒かかった。原因は未確認。ふたを閉じると、`caffeinate` でも止まる。
- **8 コアで 1 本ずつ回る。** 1 周（6 起点）が約 4 分なので、一晩で約 100 周が上限の目安。
- **確認用の評価を持つ分、探索用が減る。** 起点は 6 つのうち半分が確認用で、探索用は 3 起点になる。
- **記録は Git の外（SQLite）にある**（ADR-0054 と同じ）。数字は、`evals/export.py` で `docs/eval-results.md` に書き出す。
- **Claude の残高をサイクルが使う。** 上限に達したら止まる（下の決まり）。本番の分を残すため。
- **自動でコードを書き換えるので、作業コピーが荒れるおそれがある。** 使い捨ての作業コピーで試し、候補は差分のファイルで MLflow の成果物に残す。ブランチは増やさない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| 置き場 | `evals/cycle/`。記録は ADR-0054 の MLflow（実験 `storechat-cycle` を足す） |
| 採否の規則（予測） | 探索用の起点で、今の最良を超えたものだけ残す。初期値: 探索用の起点の過半で良く、平均の RMSSE が 0.005 以上良い。幅は、最初の 1 周で測ってから見直す |
| 採否の規則（チャット） | 探索用の質問で、合格率が下がらず、不合格の理由が増えない。基準は、N-02 の 90% を下回らない |
| 確認用の評価（予測） | 起点を分ける。探索用 731・912・1040、確認用 821・1004・1068（初期案）。さらに、別の乱数の種で作った評価専用のデータを持つ。既存の seed と数字は変えない |
| 確認用の評価（チャット） | 質問の集合（`cases.json` の 39 件）を、探索用と確認用に分ける。割合は、作るときに決める |
| 確認用を見る場面 | 人が採用を決めるときだけ。見た回数を、MLflow のタグに残す |
| 書き換えさせない物 | 採点の定義（`compare.py` の `score`・`judging.py`・`cases.json`・合格基準）。サイクルが編集できるのは、予測のコード・特徴量・プロンプトだけ。変えるときは人が ADR で決める |
| 実験の作業コピー | 使い捨ての `git worktree`（scratchpad 側）。main の作業コピーは触らない。終わったら、自分で作った物だけ後始末する |
| 採用 | 良かった変更は、差分のファイルとして記録だけ残す。人の「y」で main に入れる。テストを書き換えて通さない |
| 費用の上限 | Claude と Gemini は、サイクル専用の鍵を作り、1 日の上限を決める。金額は、最初の 1 周で 1 回の実費を測ってから決める（未決）。上限に達したら、サイクルは止まる |
| 1 回の実行の上限 | 実験の数と時間。値は、最初の 1 周のあとに決める（未決） |
| 鍵 | 本番の API の鍵は使わない。環境変数から読み、表示も保存もしない |
| 実行 | 始めるのは人。夜通し回すときは、回数と所要時間の目安を示して承認を取る |

## 未確認のこと

- チャットの評価 1 回の Claude の費用（今の記録には出ていない）。
- Anthropic の Console で、サイクル専用の鍵に、月または日の上限を付けられるか。
- 眠りで止まった原因（スリープなのか、ほかか）。
- GPU 版の LightGBM が、このデータで CPU より速いか。
- LightGBM と Chronos-2 の予測を混ぜると、LightGBM だけより良くなるか。
- GEPA でプロンプトを磨くのを使うか（別の判断）。

## 出典

- [freeCodeCamp: autoresearch](https://www.freecodecamp.org/news/build-an-ai-agent-that-runs-its-own-llm-experiments-with-autoresearch/)・[DataCamp: autoresearch](https://www.datacamp.com/tutorial/guide-to-autoresearch)（解説記事）
- [GEPA](https://arxiv.org/abs/2507.19457)
- [The reusable holdout](https://research.google/blog/the-reusable-holdout-preserving-validity-in-adaptive-data-analysis/)
- [LightGBM: GPU のガイド](https://lightgbm.readthedocs.io/en/latest/GPU-Performance.html)
- [Forecasting Retail Sales at Every Grain（arXiv 2610.25170）](https://arxiv.org/pdf/2610.25170)
- [Cloud Run の料金](https://cloud.google.com/run/pricing)・[Cloud Run ジョブの GPU](https://docs.cloud.google.com/run/docs/configuring/jobs/gpu)（クラウドへ移すときの材料）
- [MLflow: GCP へのデプロイ](https://mlflow.org/docs/latest/self-hosting/deploy-to-cloud/gcp/)（同上）
- [Modal の料金](https://modal.com/pricing)（同上）
