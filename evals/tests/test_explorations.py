"""調べた答え（docs/adr/0072-bigquery-fallback.md）の判定と、評価の流し方。T-582・T-588・T-589。本物の AI は呼ばない。"""
import json
import re

import pytest

import judging
import run
from test_run import api, write_cases  # noqa: F401  （api は fixture）

PERIOD = {"from": "2026-11-01", "to": "2026-11-30"}


def explored(rows, columns=("立地", "客単価", "客数"), period=PERIOD):
    return {"kind": "exploration", "period": period, "columns": [{"name": name, "type": "text"} for name in columns],
            "rows": rows, "truncated": False, "sql": "SELECT 1"}


def judge(rows, truth):
    expect = {"outcome": "answered", "kind": "exploration", "truth": "SELECT …", "period": ["2026-11-01", "2026-11-30"]}
    return judging.judge({"expect": expect}, 200, {"outcome": "answered", "result": explored(rows)}, truth)


TRUTH = [["駅前|station", 1312.69], ["郊外|suburb", 1545.68]]


def test_正解の行が_答えの表に全部あれば合格_順と余分な列は問わない():
    assert judge([["suburb", "1545.7", "30441"], ["station", "1312.7", "62136"]], TRUTH) == (True, "")


def test_数が違えば不合格():
    passed, reason = judge([["suburb", "1545.7", "1"], ["station", "1399.0", "2"]], TRUTH)
    assert not passed and "駅前|station" in reason and "郊外" not in reason


def test_数が別の行にあれば不合格():
    passed, _ = judge([["station", "1545.7", "1"], ["suburb", "1312.7", "2"]], TRUTH)
    assert not passed


def test_同じ数の正解が_3_行あれば_答えにも_3_行いる():
    truth = [[7], [5], [5], [5]]
    assert judge([["a", "7", ""], ["b", "5", ""], ["c", "5", ""], ["d", "5", ""]], truth)[0]
    assert not judge([["a", "7", ""], ["b", "5", ""], ["c", "5", ""]], truth)[0]


def test_割合は_パーセントでも比でも合格_近いだけの小さい数は不合格():
    truth = [["日用品", "3.09%"]]
    assert judge([["日用品", "3.09", ""]], truth)[0]
    assert judge([["日用品", "3.1%", ""]], truth)[0]
    assert judge([["日用品", "0.0309", ""]], truth)[0]
    assert not judge([["日用品", "0.05", ""]], truth)[0]
    assert not judge([["日用品", "3.4", ""]], truth)[0]


def test_大きい数は_丸めの差だけを許す():
    assert judge([["a", "1342789715", ""]], [[1342789715]])[0]
    assert judge([["a", "1,342,789,715 円", ""]], [[1342789715]])[0]
    assert not judge([["a", "1343510027", ""]], [[1342789715]])[0]


def test_期間が違えば不合格_期間の期待が無ければ見ない():
    rows, truth = [["a", "1", ""]], [[1]]
    other = {"from": "2023-12-01", "to": "2026-11-30"}
    assert judge(rows, truth) == (True, "")
    expect = {"outcome": "answered", "kind": "exploration", "truth": "…", "period": ["2026-11-01", "2026-11-30"]}
    body = {"outcome": "answered", "result": explored(rows, period=other)}
    passed, reason = judging.judge({"expect": expect}, 200, body, truth)
    assert not passed and "期間" in reason
    del expect["period"]
    assert judging.judge({"expect": expect}, 200, body, truth)[0]


def test_正解が空なら_合格にしない():
    assert not judge([["a", "1", ""]], [])[0]


CASE = {"id": "X-01", "test": "T-581", "question": "立地ごとの客単価は？",
        "expect": {"outcome": "answered", "kind": "exploration", "truth": "SELECT 1", "period": ["2026-11-01", "2026-11-30"]}}
REFUSED = {"outcome": "refused_out_of_scope", "message": "その集計は、まだできません。", "conversation_id": "c1", "answer_id": 7, "can_explore": True}


@pytest.mark.parametrize("rows, code", [([["station", "1312.7", "1"]], 0), ([["station", "1", "1"]], 1)])
def test_印の付いた断りは_続けて調べ_その答えを採点する(api, tmp_path, monkeypatch, rows, code):  # noqa: F811
    asked = []
    original = run.call

    def call(url, body=None, token=None):
        if url.endswith("/chat/explore"):
            asked.append((body, token))
            return 200, {"outcome": "answered", "result": explored(rows), "conversation_id": "c1", "answer_id": 7}
        return original(url, body, token)

    monkeypatch.setattr(run, "call", call)
    monkeypatch.setattr(run, "truth_rows", lambda sql: [["駅前|station", 1312.69]] if sql == "SELECT 1" else None)
    api.answers = {CASE["question"]: REFUSED}
    write_cases(tmp_path, monkeypatch, [CASE])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == code
    assert asked == [({"conversation_id": "c1", "answer_id": 7}, "fake-token")] * 3  # 1 問を 3 回ずつ（ADR-0074）


def test_調べられなければ_断りのまま採点する(api, tmp_path, monkeypatch, capsys):  # noqa: F811
    original = run.call
    monkeypatch.setattr(run, "call", lambda url, body=None, token=None: (502, {"code": "ai_unavailable"}) if url.endswith("/chat/explore") else original(url, body, token))
    monkeypatch.setattr(run, "truth_rows", lambda sql: [[1]])
    api.answers = {CASE["question"]: REFUSED}
    write_cases(tmp_path, monkeypatch, [CASE])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 1
    assert "outcome が refused_out_of_scope" in capsys.readouterr().out


def explorations(rounds):
    """1 問を何度も流すときの、/chat/explore の代わり。rounds は、聞かれた順の答え（None は、調べられない）。"""
    left = list(rounds)

    def answer():
        rows = left.pop(0)
        if rows is None:
            return 502, {"code": "ai_unavailable"}
        return 200, {"outcome": "answered", "result": explored(rows), "conversation_id": "c1", "answer_id": 7}

    return answer, left


RIGHT, WRONG = [["station", "1312.7", "1"]], [["station", "6.6", "1"]]


@pytest.mark.parametrize("name, rounds, code, summary", [
    ("全部正しい", [RIGHT] * 30, 0, "合格 30/30（100%。基準 90%）、誤答 0"),
    ("断りが 1 割", [RIGHT] * 27 + [None] * 3, 0, "合格 27/30（90%。基準 90%）、誤答 0"),
    ("断りが 1 割より多い", [RIGHT] * 26 + [None] * 4, 1, "合格 26/30（87%。基準 90%）、誤答 0"),
    ("誤答が 1 つ", [RIGHT] * 29 + [WRONG], 1, "合格 29/30（97%。基準 90%）、誤答 1"),
])
def test_調べる答えは_3_回ずつ流し_誤答が_1_つでもあれば不合格(api, tmp_path, monkeypatch, capsys, name, rounds, code, summary):  # noqa: F811
    """T-589（docs/adr/0074-explore-twice.md）"""
    original = run.call
    answer, left = explorations(rounds)
    monkeypatch.setattr(run, "call", lambda url, body=None, token=None: answer() if url.endswith("/chat/explore") else original(url, body, token))
    monkeypatch.setattr(run, "truth_rows", lambda sql: [["駅前|station", 1312.69]])
    api.answers = {CASE["question"]: REFUSED}
    write_cases(tmp_path, monkeypatch, [{**CASE, "id": f"X-{n:02d}"} for n in range(1, 11)])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert left == [], "1 問を 3 回ずつ聞く"
    out = capsys.readouterr().out
    assert summary in out, name
    assert stop.value.code == code, name


def test_用意した集計の質問は_1_回だけ流す(api, tmp_path, monkeypatch, capsys):  # noqa: F811
    api.answers = {}
    write_cases(tmp_path, monkeypatch, [{"id": "Q-01", "test": "T-25", "question": "月別の売上", "expect": {"outcome": "answered"}}])
    with pytest.raises(SystemExit):
        run.main()
    assert len(api.chats) == 1
    assert "誤答" not in capsys.readouterr().out


@pytest.mark.parametrize("label", ["station", "駅", "駅前", "駅チカ", "駅前・駅中", "駅近"])
def test_客単価の駅は_呼び名が違っても合格_数が違えば不合格(label):
    """T-588（docs/adr/0074-explore-twice.md）"""
    cases = json.loads((run.HERE / "explorations.json").read_text(encoding="utf-8"))
    sql = next(case["expect"]["truth"] for case in cases if case["id"] == "X-05")
    names = re.search(r"THEN '([^']+)'", sql).group(1)
    assert judge([[label, "1312.7", "62136"]], [[names, 1312.71]])[0]
    assert not judge([[label, "6.6", "12427200"]], [[names, 1312.71]])[0]
    assert not judge([["郊外", "1312.7", "62136"]], [[names, 1312.71]])[0]


def test_評価の_10_問には_正解の_SQL_と質問がそろっている():
    cases = json.loads((run.HERE / "explorations.json").read_text(encoding="utf-8"))
    assert [case["id"] for case in cases] == [f"X-{n:02d}" for n in range(1, 11)]
    for case in cases:
        assert case["expect"]["outcome"] == "answered" and case["expect"]["kind"] == "exploration"
        assert case["expect"]["truth"].startswith("SELECT ")
