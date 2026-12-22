#!/usr/bin/env python3
"""予測の比較の結果（compare.py が書く JSON）を、MLflow の実験 storechat-forecast に記録する（docs/adr/0054-mlflow-evals.md）。

使い方（MLflow の venv で）:
  python evals/forecast/log_results.py evals/forecast/results.json --dataset 3y --context 1024 --data evals/forecast/data.npz
方式 × データごとに 1 つの実行にする（名前は「データ/方式」）。同じ名前の実行があれば、そこへ書き足す（重複を作らない）。
起点は増えうるので、起点の一覧と数（origins・origin_count）はタグに置く。起点の数が違う方式どうしの平均は、そのままでは比べられない。
"""
import argparse
import hashlib
import json
import sys
from pathlib import Path

import mlflow

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from common import git_commit, tracking_uri  # noqa: E402

EXPERIMENT = "storechat-forecast"
METRICS = ("rmsse", "wape", "bias", "seconds")
HORIZON = 28


def run_name(dataset, method):
    return f"{dataset}/{method}"


def existing_run(experiment_id, name):
    found = mlflow.search_runs([experiment_id], filter_string=f"tags.mlflow.runName = '{name}'", output_format="list")
    return found[0].info.run_id if found else None


def log_method(experiment_id, method, origins, dataset, context, data_sha, commit, source):
    """1 つの方式の、起点ごとの結果を 1 つの実行に記録する。実行があれば書き足す（パラメーターは、作るときだけ書く）。"""
    name = run_name(dataset, method)
    run_id = existing_run(experiment_id, name)
    names = sorted(origins, key=int)
    with mlflow.start_run(run_id=run_id, run_name=None if run_id else name, experiment_id=experiment_id):
        if not run_id:
            mlflow.log_params({"method": method, "dataset": dataset, "horizon": HORIZON, "context": context, "data_sha256": data_sha or ""})
        mlflow.set_tags({"commit": commit, "kind": "forecast", "source": source, "origins": ",".join(names), "origin_count": str(len(names))})
        for metric in METRICS:
            values = [float(origins[origin][metric]) for origin in names]
            mlflow.log_metric(f"{metric}_mean", sum(values) / len(values))
            for origin, value in zip(names, values):
                mlflow.log_metric(f"{metric}/o{origin}", value)


def log_results(results, dataset, context, data_sha, commit, source):
    experiment = mlflow.set_experiment(EXPERIMENT)
    for method, origins in results.items():
        log_method(experiment.experiment_id, method, origins, dataset, context, data_sha, commit, source)


def sha256(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for block in iter(lambda: handle.read(1 << 20), b""):
            digest.update(block)
    return digest.hexdigest()[:12]


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("results", help="compare.py が書いた JSON")
    parser.add_argument("--dataset", required=True, help="データの呼び名（例: 3y・7y）")
    parser.add_argument("--context", type=int, default=1024)
    parser.add_argument("--data", default="", help="評価に使った npz（中身の識別に、先頭 12 桁のハッシュを残す）")
    args = parser.parse_args()
    mlflow.set_tracking_uri(tracking_uri())
    results = json.loads(Path(args.results).read_text(encoding="utf-8"))
    data_sha = sha256(args.data) if args.data else ""
    log_results(results, args.dataset, args.context, data_sha, git_commit(), Path(args.results).name)
    print(f"記録しました: {EXPERIMENT}（{args.dataset}。{', '.join(results)}）")


if __name__ == "__main__":
    main()
