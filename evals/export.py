#!/usr/bin/env python3
"""MLflow の記録を、Git に入れる文書 docs/eval-results.md に書き出す（docs/adr/0054-mlflow-evals.md）。

MLflow の記録は、サーバーの SQLite ファイルにあって、Git の外にある。数字を文書として残し、差分を見られるようにするためのもの。
使い方: python evals/export.py   （scripts/evals.sh と evals/conversations/run.sh の終わりで流れる）
"""
import sys
import time
from pathlib import Path

import mlflow

from common import tracking_uri

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "docs" / "eval-results.md"
LATEST = 10  # 質問の評価と会話の探索は、新しい順にこの数だけ載せる
NONE = "まだ記録がありません。"


def runs_of(name):
    experiment = mlflow.get_experiment_by_name(name)
    if experiment is None:
        return []
    return mlflow.search_runs([experiment.experiment_id], order_by=["attributes.start_time DESC"], output_format="list")


def when(run):
    return time.strftime("%Y-%m-%d %H:%M", time.localtime(run.info.start_time / 1000))


def forecast_section():
    runs = runs_of("storechat-forecast")
    if not runs:
        return [NONE]
    datasets = {}
    for run in runs:
        datasets.setdefault(run.data.params["dataset"], []).append(run)
    lines = ["データの呼び名（3y・7y）は、年数。起点は、隠す 28 日の始まり（日の番号）。RMSSE は小さいほど当たる。",
             "起点の数が違う行は、平均の条件が違うので、そのままは比べられない。", ""]
    for dataset in sorted(datasets):
        lines += [f"### {dataset}", "", "| 方式 | 起点の数 | RMSSE | WAPE | 偏り | 秒（1 起点あたり） |", "|---|---|---|---|---|---|"]
        for run in sorted(datasets[dataset], key=lambda item: item.data.metrics["rmsse_mean"]):
            m = run.data.metrics
            lines.append(f"| {run.data.params['method']} | {run.data.tags['origin_count']} | {m['rmsse_mean']:.3f} | "
                         f"{m['wape_mean'] * 100:.1f}% | {m['bias_mean'] * 100:+.1f}% | {m['seconds_mean']:.0f} |")
        lines.append("")
    return lines


def question_section():
    runs = runs_of("storechat-questions")[:LATEST]
    if not runs:
        return [NONE]
    lines = ["| 日時 | コミット | 質問の集合 | 件数 | 合格率 | 基準 | いちばん遅い回答（秒） |", "|---|---|---|---|---|---|---|"]
    for run in runs:
        m, p = run.data.metrics, run.data.params
        slowest = m.get("answer_seconds/max")
        lines.append(f"| {when(run)} | {run.data.tags.get('commit', '')} | {p.get('cases', '')} | {p.get('count', '')} | "
                     f"{m.get('pass_rate', 0):.0%} | {float(p.get('threshold', 0)):.0%} | {'' if slowest is None else f'{slowest:.1f}'} |")
    return lines


def conversation_section():
    runs = runs_of("storechat-conversations")[:LATEST]
    if not runs:
        return [NONE]
    items = sorted({key.split("/", 1)[1] for run in runs for key in run.data.metrics if key.startswith("pass/")})
    lines = ["各項目は「合格/不合格/不明」の数。結果は、合否の基準にしない（ADR-0039）。", "",
             "| 開始 | コミット | 会話 | " + " | ".join(items) + " | Claude の費用（円） |", "|---|---|---|" + "---|" * len(items) + "---|"]
    for run in runs:
        m = run.data.metrics
        cells = [f"{m.get(f'pass/{item}', 0):.0f}/{m.get(f'fail/{item}', 0):.0f}/{m.get(f'unknown/{item}', 0):.0f}" for item in items]
        lines.append(f"| {run.data.tags.get('started', when(run))} | {run.data.tags.get('commit', '')} | {m.get('conversations', 0):.0f} | "
                     + " | ".join(cells) + f" | {m.get('claude_yen', 0):.0f} |")
    return lines


def build(uri):
    mlflow.set_tracking_uri(uri)
    lines = ["# 評価の結果", "",
             "このファイルは evals/export.py が MLflow から書き出す。手で直さない（[ADR-0054](adr/0054-mlflow-evals.md)）。",
             "記録の元は MLflow（開発用サーバー）。画面は `scripts/mlflow.sh start` のあと http://localhost:5100。", "",
             "## 予測の方法の比較", "", *forecast_section(), "",
             "## 質問の評価", "", *question_section(), "",
             "## 会話の探索", "", *conversation_section(), ""]
    return "\n".join(lines)


def main():
    OUTPUT.write_text(build(tracking_uri()), encoding="utf-8")
    print(f"書き出しました: {OUTPUT.relative_to(ROOT)}")


if __name__ == "__main__":
    sys.exit(main())
