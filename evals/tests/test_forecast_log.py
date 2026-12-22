"""予測の比較の結果を MLflow に記録する（evals/forecast/log_results.py。docs/adr/0054-mlflow-evals.md）。"""
import mlflow
import pytest

from forecast import log_results


def one(rmsse, wape=0.3, bias=-0.01, seconds=1.0):
    return {"rmsse": rmsse, "wape": wape, "bias": bias, "seconds": seconds}


def sample():
    return {
        "lgbm": {"731": one(0.8, seconds=30.0), "1068": one(0.6, seconds=50.0)},
        "naive7": {"731": one(1.1, seconds=0.0), "1068": one(1.0, seconds=0.0)},
    }


@pytest.fixture
def uri(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く。リポジトリに作らせない
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    mlflow.set_tracking_uri(uri)
    return uri


def runs():
    experiment = mlflow.get_experiment_by_name("storechat-forecast")
    assert experiment is not None, "実験 storechat-forecast がない"
    return {run.info.run_name: run for run in mlflow.search_runs([experiment.experiment_id], output_format="list")}


def record(results, dataset="3y", **extra):
    log_results.log_results(results, dataset=dataset, context=1024, data_sha="abc123", commit="deadbee", source="results.json", **extra)


def test_方式ごとに_実行が作られ_平均と起点ごとの値が残る(uri):
    record(sample())
    found = runs()
    assert set(found) == {"3y/lgbm", "3y/naive7"}
    lgbm = found["3y/lgbm"]
    assert lgbm.data.metrics["rmsse_mean"] == pytest.approx(0.7)
    assert lgbm.data.metrics["seconds_mean"] == pytest.approx(40.0)
    assert lgbm.data.metrics["rmsse/o731"] == 0.8
    assert lgbm.data.metrics["rmsse/o1068"] == 0.6
    assert lgbm.data.tags["origins"] == "731,1068"  # 起点は増えうるので、書き換えられるタグに置く（パラメーターは後から変えられない）
    assert lgbm.data.tags["origin_count"] == "2"
    assert lgbm.data.params["method"] == "lgbm"
    assert lgbm.data.params["dataset"] == "3y"
    assert lgbm.data.params["context"] == "1024"
    assert lgbm.data.params["data_sha256"] == "abc123"
    assert lgbm.data.tags["commit"] == "deadbee"
    assert lgbm.data.tags["kind"] == "forecast"


def test_同じ結果をもう一度記録しても_実行は増えない(uri):
    record(sample())
    record(sample())
    assert len(runs()) == 2


def test_起点が増えたら_同じ実行を_更新する(uri):
    record(sample())
    more = sample()
    more["lgbm"]["821"] = one(1.0)
    record(more)
    found = runs()
    assert len(found) == 2
    assert found["3y/lgbm"].data.tags["origins"] == "731,821,1068"
    assert found["3y/lgbm"].data.metrics["rmsse_mean"] == pytest.approx((0.8 + 1.0 + 0.6) / 3)


def test_データが違えば_別の実行(uri):
    record(sample(), dataset="3y")
    record(sample(), dataset="7y")
    assert set(runs()) == {"3y/lgbm", "3y/naive7", "7y/lgbm", "7y/naive7"}
