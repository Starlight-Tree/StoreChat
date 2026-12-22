"""改良サイクルの記録（evals/cycle/log_mlflow.py。docs/adr/0056-improvement-cycle.md・0054-mlflow-evals.md）。

evaluate.py は、1 周ごとに log.jsonl へ 1 行を足す（評価用の venv には mlflow が無い）。
log_mlflow.py は、その行を MLflow の実験 storechat-cycle に、1 周 = 1 実行で写す。まだ写していない周だけを足す。
"""
import json

import mlflow
import pytest

from cycle import log_mlflow


def lap(stamp="20261223-020000", keep=True, candidate=None, best=None, seconds=130.0, patch=""):
    candidate = candidate or {"731": 0.80, "912": 0.90, "1040": 0.70}
    best = best or {"731": 0.82, "912": 0.91, "1040": 0.72}
    return {"time": stamp, "keep": keep, "reason": "探索用の起点 3 つのうち 3 つで上回り、平均が 0.0167 良くなった",
            "candidate": candidate, "best": best, "seconds": seconds, "patch": patch}


@pytest.fixture
def uri(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く。リポジトリに作らせない
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    mlflow.set_tracking_uri(uri)
    return uri


def runs():
    experiment = mlflow.get_experiment_by_name("storechat-cycle")
    assert experiment is not None, "実験 storechat-cycle がない"
    return {run.info.run_name: run for run in mlflow.search_runs([experiment.experiment_id], output_format="list")}


def test_1周が_1実行になり_平均と_良くなった幅と_起点ごとの値が残る(uri):
    log_mlflow.log_laps([lap()], commit="deadbee")
    found = runs()
    assert set(found) == {"20261223-020000"}
    run = found["20261223-020000"]
    assert run.data.metrics["rmsse_mean"] == pytest.approx((0.80 + 0.90 + 0.70) / 3)
    assert run.data.metrics["best_rmsse_mean"] == pytest.approx((0.82 + 0.91 + 0.72) / 3)
    assert run.data.metrics["gain"] == pytest.approx(0.0167, abs=1e-4)  # 良くなった幅（最良 − 候補。正なら良くなった）
    assert run.data.metrics["rmsse/o731"] == 0.80
    assert run.data.metrics["seconds"] == 130.0
    assert run.data.tags["keep"] == "true"
    assert run.data.tags["kind"] == "cycle"
    assert run.data.tags["commit"] == "deadbee"
    assert "良くなった" in run.data.tags["reason"]


def test_戻した周は_keepがfalse(uri):
    log_mlflow.log_laps([lap(keep=False, candidate={"731": 0.83, "912": 0.92, "1040": 0.73})], commit="deadbee")
    run = runs()["20261223-020000"]
    assert run.data.tags["keep"] == "false"
    assert run.data.metrics["gain"] < 0


def test_同じ周をもう一度写しても_実行は増えない(uri):
    log_mlflow.log_laps([lap()], commit="deadbee")
    log_mlflow.log_laps([lap()], commit="deadbee")
    assert len(runs()) == 1


def test_新しい周だけが_足される(uri):
    log_mlflow.log_laps([lap()], commit="deadbee")
    done = log_mlflow.log_laps([lap(), lap(stamp="20261223-030000", keep=False)], commit="deadbee")
    assert done == 1  # 戻りは、今回足した周の数
    assert set(runs()) == {"20261223-020000", "20261223-030000"}


def test_残した周は_候補の差分を成果物に残す_戻した周は残さない(uri, tmp_path):
    patch = tmp_path / "a.patch"
    patch.write_text("--- a\n+++ b\n")
    log_mlflow.log_laps([lap(patch=str(patch)), lap(stamp="20261223-030000", keep=False)], commit="deadbee")
    client = mlflow.MlflowClient()
    kept, dropped = runs()["20261223-020000"], runs()["20261223-030000"]
    assert [item.path for item in client.list_artifacts(kept.info.run_id)] == ["a.patch"]
    assert client.list_artifacts(dropped.info.run_id) == []


def test_log_jsonlを読む_空行は飛ばし_無ければ空(tmp_path):
    path = tmp_path / "log.jsonl"
    assert log_mlflow.read_laps(path) == []
    path.write_text(json.dumps(lap(), ensure_ascii=False) + "\n\n" + json.dumps(lap(stamp="x"), ensure_ascii=False) + "\n")
    assert [item["time"] for item in log_mlflow.read_laps(path)] == ["20261223-020000", "x"]
