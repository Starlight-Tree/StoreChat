# 予測の改良サイクルの手順（docs/adr/0056-improvement-cycle.md）

エージェント（Claude Code）が、この手順で予測の改良を自動で回す。人が始める。夜通し回すときは、回数と所要時間の目安を示して承認を取る。

## 決まり（破らない）

- 変えてよいのは、作業コピーの `forecaster/` の予測のコード（`model.py` の特徴量・パラメータ）だけ。
- 次は、変えない。変わっていると `evaluate.py` が「評価できない」（終了コード 2）で止める: `evals/cycle/rules.py` の `PROTECTED_FILES`（採点の定義・合格基準・この規則）。
- テストを書き換えて通さない。`forecaster/` のテスト（`cd forecaster && ~/venv-forecaster/bin/python -m pytest`）は、変更のあとも通ること。
- 確認用の起点（821・1004・1068）は見ない。測らない。
- main の作業コピーは触らない。実験は、使い捨ての worktree で行う。ブランチは増やさない。
- 良かった変更を main に入れるのは、人の「y」のあと。

## 1 周

1. 準備（最初の 1 回）: 開発コンテナの中で `git worktree add --detach /workspaces/StoreChat/.claude/handoff/cycle-work HEAD`（コンテナから見えるのは、リポジトリの中だけ。`.claude/handoff/` は Git に入れない）。worktree の作成・評価・片付けは、すべてコンテナの中で行う（ホストの git とは、worktree の記録のパスが食い違う）。
2. 変更案を 1 つ考え、worktree の `forecaster/` を編集する。理由は 1 行で記録する。
3. `forecaster/` のテストを流す。落ちたら、案を直すか戻す。
4. 評価: `~/venv-forecaster/bin/python evals/cycle/evaluate.py --work /workspaces/StoreChat/.claude/handoff/cycle-work`。1 回が約 3 分（3 起点）。
5. 終了コードで決める。
   - 0（残す）: 差分が `evals/cycle/candidates/` に保存され、`best.json` が更新される。`git -C /workspaces/StoreChat/.claude/handoff/cycle-work add forecaster/` で、残した形を index に入れる（コミットはしない）。次の案は、この続きから。
   - 1（戻す）: `git -C /workspaces/StoreChat/.claude/handoff/cycle-work checkout -- forecaster/` と `git -C /workspaces/StoreChat/.claude/handoff/cycle-work clean -fd forecaster/`（この案で足した新しいファイル）で戻す。index の形に戻るので、前の周で残した変更は消えない。
   - 2（評価できない）: 理由を読み、案を直す。保護された物を触ろうとしていないか確かめる。
6. 上限（1 回の実行で、変更案 10 回か、測定の合計 2 時間の早いほう）に達したら止まる。止まった理由と、残した候補の一覧（`evals/cycle/log.jsonl`）を報告する。

## 終わりに

- 記録: `scripts/mlflow.sh start` のあと `~/venv-mlflow/bin/python evals/cycle/log_mlflow.py`。MLflow の実験 `storechat-cycle` に、まだ写していない周だけが足される（残した周は、差分も付く）。
- 採用の候補（`candidates/*.patch`）と、それぞれの探索用の点を示す。確認用の評価は、人が採用を決めるときに 1 回だけ流す。
- worktree は、自分で作った物だけ、後始末する（消す前に一覧を見せて承認）。
