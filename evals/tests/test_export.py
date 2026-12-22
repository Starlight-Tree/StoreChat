"""MLflow の記録を、Git に入れる文書に書き出す（evals/export.py。docs/adr/0054-mlflow-evals.md）。"""
import sys
from pathlib import Path

import mlflow
import pytest

import export
from forecast import log_results

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "conversations"))
import simulate  # noqa: E402


def one(rmsse, wape=0.3, bias=-0.01, seconds=1.0):
    return {"rmsse": rmsse, "wape": wape, "bias": bias, "seconds": seconds}


@pytest.fixture
def store(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    mlflow.set_tracking_uri(uri)

    forecast = {"lgbm": {"731": one(0.8, seconds=30.0), "1068": one(0.6, wape=0.31, seconds=50.0)},
                "chronos2": {"1068": one(0.82, wape=0.32, bias=-0.022, seconds=128.0)}}
    log_results.log_results(forecast, dataset="3y", context=1024, data_sha="abc", commit="deadbee", source="results.json")

    mlflow.set_experiment("storechat-questions")
    with mlflow.start_run(run_name="cases.json@abc1234"):
        mlflow.set_tags({"commit": "abc1234", "kind": "questions"})
        mlflow.log_params({"cases": "cases.json", "count": 39, "threshold": 0.9})
        mlflow.log_metrics({"pass_rate": 0.95, "answer_seconds/max": 8.4})

    mlflow.set_experiment("storechat-conversations")
    run = {"started": "20261214-183747", "commit": "8284f07", "items": ["intent", "tone"], "claude_yen": 12.0,
           "conversations": [{"id": "S01", "turns": [], "verdicts": {
               "intent": {"verdict": "pass", "turn": 1, "reason": ""}, "tone": {"verdict": "fail", "turn": 2, "reason": "そっけない"}}}]}
    with mlflow.start_run(run_name=run["started"]):
        mlflow.set_tags({"kind": "conversations", "commit": run["commit"], "started": run["started"]})
        simulate.save(run)
    return uri


def test_書き出した文書は_手で直さないと書いてある(store):
    assert "evals/export.py が MLflow から書き出す" in export.build(store)


def test_予測の比較は_データごとに_RMSSE_の小さい順(store):
    text = export.build(store)
    assert "### 3y" in text
    lines = [line for line in text.splitlines() if line.startswith("| lgbm ") or line.startswith("| chronos2 ")]
    assert lines[0].startswith("| lgbm | 2 | 0.700 | 30.5% |")  # 平均 RMSSE 0.7、WAPE の平均 30.5%
    assert lines[1].startswith("| chronos2 | 1 | 0.820 |")


def test_起点の数が違う行を_そのまま比べないと注意する(store):
    assert "起点の数が違う" in export.build(store)


def test_質問の評価は_コミットと合格率が出る(store):
    text = export.build(store)
    assert "## 質問の評価" in text
    assert "abc1234" in text and "95%" in text and "cases.json" in text


def test_会話の探索は_項目ごとの合格数が出る(store):
    text = export.build(store)
    assert "## 会話の探索" in text
    row = next(line for line in text.splitlines() if "8284f07" in line)
    assert "20261214-183747" in row
    assert "1/0/0" in row  # intent: 合格 1・不合格 0・不明 0
    assert "0/1/0" in row  # tone: 不合格 1


def test_記録が無い実験は_無いと書く(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    uri = f"sqlite:///{tmp_path}/empty.db"
    text = export.build(uri)
    assert text.count("まだ記録がありません") == 3
