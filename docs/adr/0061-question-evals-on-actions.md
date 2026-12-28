# ADR-0061: 質問の評価を GitHub Actions でも流し、Claude API には鍵を置かずに WIF で入る

ステータス: Accepted ｜ 日付: 2026-12-23 ｜ テーマ: テスト方針 ｜ 要件: N-01・N-02・N-14

## 決めたこと

質問の評価（`evals/run.py`）を、GitHub Actions でも流す。手元の `scripts/evals.sh` は残す。

質問の評価は、本物の Claude に、質問カタログの 43 問（N-02。決めたときは 39 問）と、続きの質問の台本 13 本（1 本 2 問。N-14。決めたときは 10 本）を聞く。それぞれ、期待する答えになった割合が 90% 以上で合格。

| 項目 | 決め |
|---|---|
| いつ流すか | ① `main` へのプッシュで、AI への指示・モデル・判定に関わるファイルが変わったとき（CI のジョブの 1 つ）② 週に 1 回（月曜 6:00）③ 手で始めたとき |
| 合否 | どちらかの合格率が 90% 未満なら、ジョブを失敗にする。① は CI の中なので、Deploy が CI を待つところで止まり、本番に出ない |
| Claude API への入り方 | 鍵を置かない。GitHub が実行ごとに出す身元のトークン（OIDC）を、Anthropic の短い期限のトークンに替える（Workload Identity Federation。以下 WIF） |
| 上限 | 新しい上限は作らない。組織の今の月の上限（$50。本番・MixSim と共通）の内側で、アプリの上限・身元の決まり・ワークフローの起動の絞りの 3 つで、CI の使う量を抑える（下の「作るときの決まり」） |
| 記録 | 結果は、実行の要約と成果物に残す。MLflow への記録と `docs/eval-results.md` の書き出しは、今までどおり手元（[ADR-0054](0054-mlflow-evals.md)・[ADR-0060](0060-forecast-eval-on-actions.md) と同じ） |

## 理由

- **回帰の評価は、変えるたびに自動で流すのが、いまの標準。** Anthropic は、合格率がほぼ 100% の回帰の評価を「続けて流して、ずれを捕まえる」もの、自動の評価を「変更のたびに CI で」流すもの、としている（出典）。質問の評価は、判定がコードの照合（`evals/judging.py`）で、AI の審査役を使わない。Anthropic が勧める「できるだけコードで判定する」形で、CI の合否に使える。
- **いまは、手元で流すのを忘れると、読み違いが本番に出る。** AI への指示やモデルを変えても、評価は手で流したときだけ。CI に入れると、Deploy の前で止まる。
- **費用が小さい。** 1 問は約 0.08 円（Haiku 5.5。手元の記録）で、59 問で 1 回約 5 円。
- **鍵を置かない形が、Anthropic のいまの案内。** CI で動くコードには WIF を案内し、API キーは身元の仕組みがない所に限る（出典）。GitHub Actions 用の手順もある。StoreChat の GCP への配備（[ADR-0016](0016-deploy-from-ci.md)・[ADR-0023](0023-build-images-before-approval.md)）も、同じ形（OIDC）で鍵を置いていない。
- **コードを変えずに入れる。** バックエンドの Go SDK（v2.25.0）は、WIF の環境変数を読む。`claude.New` は鍵を渡さずに作るので、環境変数だけで WIF に切り替わる。

## 選ばなかった案

| 案 | 理由 |
|---|---|
| 手元だけで流す（今のまま） | 流し忘れると、読み違いが本番に出る |
| CI 専用のワークスペースを作り、月の上限を分ける | CI の使い過ぎが本番の分を食わない柵になるが、設定が増える。CI は 1 回約 5 円で、下の 3 つの上限で 1 回 50 円・起動の回数も絞るので、組織の上限で足りる |
| API キーを GitHub の秘密に置く | 長く使う鍵を作り、写し、入れ替える手間と、漏れたときの範囲が残る。Anthropic は、CI には WIF を案内している |
| すべてのプッシュで流す | 画面や文書だけの変更でも、時間と費用がかかる。指示・モデル・判定のファイルに絞り、残りは週 1 回で拾う |
| PR で流す | この repo は `main` に直接プッシュし、PR を使わない。フォークからの PR に身元のトークンを渡さないためにも、`main` に絞る |
| 会話の探索（[ADR-0039](0039-conversation-exploration.md)）も CI で流す | AI が審査し、同じ会話でも判定が割れる。合否に使わない探索なので、改良するときに手元で流す |
| CI で MLflow のサーバーを立てて残す | ADR-0054 のとおり、サーバーは手元だけ。CI の結果は、要約と成果物で見る |

## 引き換え

- **CI が延びる。** 対象のファイルを変えたプッシュでは、データを作る（約 4 分。ADR-0060 の実測）のと 59 問で、CI が数分長くなり、Deploy もその分待つ。ほかのプッシュでは、評価を飛ばしてすぐ終わる。
- **本物の AI なので、同じコードでも結果が揺れうる。** 90% の線の近くでは、流し直しで合否が変わることがある。落ちたら、成果物の外れた質問を見て、揺れか読み違いかを分ける。
- **週 1 回の実行は、コードが変わらなくても費用がかかる**（月に約 20 円）。モデルの側の変化を拾うための費用。
- **Claude Console に、サービスアカウントと身元の決まりが増える。** 設定は Console で 1 回する。ワークスペースは、本番の API キーと同じ既定のもの。
- **トークンの期限。** GitHub の身元のトークンは約 5 分、Anthropic のトークンは身元の決まりで決めた長さ（600 秒）で切れる。身元のトークンは 1 つを 1 回しか交換できないので、取り直しが止まると、評価の途中で AI を呼べなくなる。
- **上限と残高は、本番・MixSim と共通。** CI が組織の月の上限（$50）や残高を使い切ると、本番のチャットも一緒に止まる。CI は 1 回 50 円まで・起動の回数も絞るので、月に数十円の見込み。
- `docs/eval-results.md` の質問の表は、手元で流したときだけ変わる。CI の結果は MLflow に入らない。

## 作るときの決まり

| 項目 | 決まり |
|---|---|
| ワークフロー | 再利用のワークフロー `.github/workflows/questions-eval.yml`（`workflow_call`・`schedule`・`workflow_dispatch`）。`ci.yml` のジョブ `questions` が、プッシュのときに呼ぶ。対象のファイルが変わっていなければ、評価を飛ばして成功にする |
| 対象のファイル | `backend/internal/chat/`・`evals/cases.json`・`evals/followups.json`・`evals/judging.py`・`evals/run.py`・`evals/common.py`・`ops/terraform-app/variables.tf`（本番のモデル）・`scripts/evals.sh`・ワークフローの 2 つ |
| データ | ADR-0060 の「データを作る」と同じ順（seed → 集計 → 予測）。ログインは Auth エミュレーター（E2E と同じ） |
| 入り方 | 権限は `contents: read` と `id-token: write`。身元のトークンを取り、`ANTHROPIC_IDENTITY_TOKEN_FILE` のファイルに書く。4 分ごとと、API を起動し直す前に取り直す（身元のトークンは約 5 分で切れ、1 つを 1 回しか交換できない）。決まり・組織・サービスアカウント・ワークスペースの ID は、リポジトリの変数に置く（秘密ではない） |
| 上限 ① アプリ | CI で起動する API に、全体の 1 日の費用の上限 `CHAT_DAILY_YEN=50` と、1 人の 1 日の質問の上限 `CHAT_DAILY_QUESTIONS=200` を渡す（手元の `scripts/evals.sh` は 1000・1000）。CI の DB は毎回作り直すので、1 回の実行で 50 円まで。質問は 2 問ずつ同時に流す（2026-12-28 から。[ADR-0054](0054-mlflow-evals.md)）。待っている質問は 1 問を仮の 20 円で数えるので、これより増やすと、この上限に当たる。超えると AI を呼ばずに断り（[ADR-0009](0009-usage-limits.md)）、評価は不合格になる |
| 上限 ② 身元の決まり | 主体が `repo:Starlight-Tree/StoreChat:ref:refs/heads/main` で始まり、持ち主が `Starlight-Tree`、`ref` が `refs/heads/main` のときだけ。フォークの PR・ほかのブランチでは取れない。範囲は `workspace:developer`、期限は 600 秒 |
| 上限 ③ ワークフロー | 起動は、プッシュ・週 1 回・手動の 3 つだけ。同時に 1 本（`concurrency`）。ジョブは 20 分で打ち切る |
| `scripts/evals.sh` | 上限の値を、環境変数で変えられるようにする。キーが無くても WIF の設定があれば、「キーがありません」と出さない |
| 記録 | MLflow は、ジョブの中の SQLite に記録し、成果物 `questions-results` に残す。合格率と外れた質問を、実行の要約に出す |
| 版 | Python 3.13 と `evals/requirements.txt`。Go などは、開発コンテナと同じ nix（[ADR-0050](0050-nix-tools.md)） |

## 確かめたこと（2026-12-23）

`main` へのプッシュの CI で 2 回流した。

| 項目 | 結果 |
|---|---|
| 1 回目（実行 `51268043184`・`aa6136e`） | 質問カタログは 39/39 で合格。続きの質問は 10 本とも `HTTP 502 ai_unavailable` で不合格になり、CI が失敗した。続きの質問の前に API を起動し直したとき、交換済みの身元のトークンをもう一度出し、Anthropic に断られた（`jti_reused`） |
| 直し（`986e2ee`） | API を起動し直す前にも、身元のトークンを取り直す |
| 2 回目（実行 `51270992665`・`986e2ee`） | 質問カタログ 39/39・続きの質問 10/10（どちらも 100%）。いちばん遅い回答は 1.6 秒 |
| 所要 | 評価のジョブは約 6 分。データを作る 3 分 14 秒、質問を聞く 1 分 35 秒 |

MLflow は、全問に「no trace tagged with mlflow.eval.requestId」の警告を出し、評価の表（assessments）を残していない（合否と終了コードには効かない）。週 1 回の定期実行と、手で始める実行は、まだ動かしていない。

## 出典

- [Anthropic: Demystifying evals for AI agents](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents)（2026-01-09。回帰の評価と能力の評価・CI で変更のたびに・判定はできるだけコードで）
- [Claude Docs: Authentication](https://platform.claude.com/docs/en/manage-claude/authentication)（CI には WIF。API キーは身元の仕組みがない所に）
- [Claude Docs: Use WIF with GitHub Actions](https://platform.claude.com/docs/en/manage-claude/wif-providers/github-actions)（身元の決まりの絞り方・環境変数・トークンの期限）
