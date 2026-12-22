#!/usr/bin/env python3
"""改良サイクルの記録（docs/adr/0056-improvement-cycle.md・0054-mlflow-evals.md）。

evaluate.py は 1 周ごとに evals/cycle/log.jsonl へ 1 行を足す（評価用の venv には mlflow が無い）。
これは、その行を MLflow の実験 storechat-cycle に、1 周 = 1 実行（名前は周の時刻）で写す。まだ写していない周だけを足す。
残した周は、候補の差分（.patch）を成果物に付ける。

使い方（MLflow の venv で）:
  python evals/cycle/log_mlflow.py
"""
import argparse
import json
import sys
from pathlib import Path

import mlflow

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from common import git_commit, tracking_uri  # noqa: E402

EXPERIMENT = "storechat-cycle"
LOG = Path(__file__).resolve().parent / "log.jsonl"


def read_laps(path):
    """log.jsonl の周を、古い順に返す。ファイルが無ければ空。"""
    path = Path(path)
    if not path.exists():
        return []
    return [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]


def mean(scores):
    return sum(scores.values()) / len(scores)


def logged_names(experiment_id):
    found = mlflow.search_runs([experiment_id], output_format="list")
    return {run.info.run_name for run in found}


def log_laps(laps, commit):
    """まだ写していない周を、1 周 1 実行で記録する。戻りは、今回足した周の数。"""
    experiment = mlflow.set_experiment(EXPERIMENT)
    done = logged_names(experiment.experiment_id)
    added = 0
    for lap in laps:
        if lap["time"] in done:
            continue
        with mlflow.start_run(run_name=lap["time"], experiment_id=experiment.experiment_id):
            mlflow.set_tags({"kind": "cycle", "keep": str(bool(lap["keep"])).lower(), "reason": lap["reason"], "commit": commit})
            mlflow.log_metrics({"rmsse_mean": mean(lap["candidate"]), "best_rmsse_mean": mean(lap["best"]), "seconds": float(lap["seconds"])})
            mlflow.log_metric("gain", mean(lap["best"]) - mean(lap["candidate"]))  # 良くなった幅。正なら候補のほうが良い
            for origin, value in lap["candidate"].items():
                mlflow.log_metric(f"rmsse/o{origin}", float(value))
            if lap["keep"] and lap.get("patch") and Path(lap["patch"]).exists():
                mlflow.log_artifact(lap["patch"])
        added += 1
    return added


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--log", default=str(LOG), help="evaluate.py が書いた log.jsonl")
    args = parser.parse_args()
    mlflow.set_tracking_uri(tracking_uri())
    added = log_laps(read_laps(args.log), git_commit())
    print(f"記録しました: {EXPERIMENT}（今回足した周: {added}）")


if __name__ == "__main__":
    main()
