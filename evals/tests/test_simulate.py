"""会話の探索（evals/conversations/simulate.py）の記録（docs/adr/0054-mlflow-evals.md）。

AI（利用者役・審査役）と API は、偽物に替える。確かめること: 実行が MLflow に残る・途中で止めても続きから再開できる。
"""
import sys
from pathlib import Path

import mlflow
import pytest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "conversations"))
import simulate  # noqa: E402


@pytest.fixture
def fake(monkeypatch, tmp_path):
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    monkeypatch.setenv("MLFLOW_TRACKING_URI", uri)
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く。リポジトリに作らせない
    monkeypatch.setattr(simulate, "PAUSE", 0)
    state = {"asked": [], "stop_after": None, "verdict": "pass"}

    def ask(question, conversation):
        state["asked"].append(question)
        return {"outcome": "answered", "message": "売上です", "result": None, "conversation_id": "c1"}, "gemini"

    def llm(system, text, output_schema):
        if output_schema is simulate.USER_SCHEMA:
            return {"message": "", "done": True}, "gemini"
        if state["stop_after"] is not None and len(state["asked"]) > state["stop_after"]:
            raise simulate.Stop("偽の上限")
        return {"verdict": state["verdict"], "turn": 1, "reason": "理由"}, "gemini"

    monkeypatch.setattr(simulate, "ask", ask)
    monkeypatch.setattr(simulate, "llm", llm)
    simulate.State.yen = 0.0
    return state, uri


def run_main(monkeypatch, *args):
    monkeypatch.setattr(sys, "argv", ["simulate.py", *args])
    simulate.main()


def runs(uri):
    mlflow.set_tracking_uri(uri)
    experiment = mlflow.get_experiment_by_name("storechat-conversations")
    assert experiment is not None, "実験 storechat-conversations がない"
    return mlflow.search_runs([experiment.experiment_id], output_format="list")


def test_実行が_MLflow_に残る(fake, monkeypatch):
    state, uri = fake
    run_main(monkeypatch, "--only", "S01,S02")
    found = runs(uri)
    assert len(found) == 1
    run = found[0]
    assert run.data.tags["kind"] == "conversations"
    assert run.data.tags["commit"]
    assert run.data.params["scenarios"] == "S01,S02"
    items = ["intent", "followup", "recovery", "tone"]  # rubric.md の「## 項目 名前: 題」の名前
    assert {key for key in run.data.metrics if key.startswith("pass/")} == {f"pass/{item}" for item in items}
    assert run.data.metrics["pass/intent"] == 2.0
    assert run.data.metrics["conversations"] == 2.0
    assert run.data.metrics["claude_yen"] == 0.0


def test_判定の中身が_成果物に残る(fake, monkeypatch):
    state, uri = fake
    state["verdict"] = "fail"
    run_main(monkeypatch, "--only", "S01")
    run = runs(uri)[0]
    saved = mlflow.artifacts.load_dict(f"runs:/{run.info.run_id}/run.json")
    assert saved["conversations"][0]["id"] == "S01"
    assert saved["conversations"][0]["verdicts"]["intent"]["verdict"] == "fail"
    assert run.data.metrics["fail/intent"] == 1.0
    report = mlflow.artifacts.load_text(f"runs:/{run.info.run_id}/report.md")
    assert "## 不合格" in report and "S01" in report


def test_止まったら_続きから再開できる(fake, monkeypatch):
    state, uri = fake
    state["stop_after"] = 1  # 1 つ目の会話の判定のあと、2 つ目で止まる
    with pytest.raises(SystemExit) as stop:
        run_main(monkeypatch, "--only", "S01,S02")
    assert stop.value.code == 2
    run = runs(uri)[0]
    assert run.data.metrics["conversations"] == 1.0
    stamp = run.info.run_name

    state["stop_after"] = None
    state["asked"].clear()
    run_main(monkeypatch, "--only", "S01,S02", "--resume", stamp)
    found = runs(uri)
    assert len(found) == 1, "再開は、同じ実行に足す"
    assert found[0].data.metrics["conversations"] == 2.0
    assert len(state["asked"]) == 1, "終わった会話は、やり直さない"


def test_会話の途中で止まっても_そこまでの費用が残る(fake, monkeypatch):
    """T-540"""
    state, uri = fake
    answer = simulate.llm

    def costly(system, text, output_schema):
        simulate.State.yen += 10
        return answer(system, text, output_schema)

    monkeypatch.setattr(simulate, "llm", costly)
    state["stop_after"] = 0  # 1 つ目の会話の判定で止まる（利用者役 10 円 ＋ 審査役 10 円）
    with pytest.raises(SystemExit):
        run_main(monkeypatch, "--only", "S01")
    run = runs(uri)[0]
    assert run.data.metrics["claude_yen"] == 20.0
    assert mlflow.artifacts.load_dict(f"runs:/{run.info.run_id}/run.json")["claude_yen"] == 20
