"""質問の評価の判定（docs/adr/0054-mlflow-evals.md）。

判定は、MLflow に移す前の evals/run.py と同じ答えを返す（N-01・N-02）。移す前の振る舞いを、そのまま固定する。
"""
import judging


def sales(rows, group_by=("month", "store"), **extra):
    return {"kind": "sales", "group_by": list(group_by), "rows": rows, **extra}


ROWS = [{"month": "2026-10", "store": 1, "amount": 100}, {"month": "2026-10", "store": 2, "amount": 200}]


def answered(result=None, message="", outcome="answered"):
    return {"outcome": outcome, "result": result, "message": message}


def test_合格の基準は_90_パーセント():
    assert judging.THRESHOLD == 0.9


def test_comparable_売上は_行と切り口の順を問わない():
    first = sales(ROWS, group_by=("month", "store"))
    second = sales(list(reversed(ROWS)), group_by=("store", "month"))
    assert judging.comparable(first) == judging.comparable(second)


def test_comparable_売上以外は_そのまま():
    result = {"kind": "ranking", "rows": [3, 1, 2]}
    assert judging.comparable(result) == result


def test_comparable_数字が違えば_違う():
    other = sales([{**ROWS[0], "amount": 101}, ROWS[1]])
    assert judging.comparable(sales(ROWS)) != judging.comparable(other)


def test_difference_種類が違う():
    assert judging.difference({"kind": "ranking"}, {"kind": "sales"}) == "結果の種類が ranking（期待は sales）"


def test_difference_切り口は_順を問わず比べる():
    got = sales(ROWS, group_by=("store", "month"))
    want = sales(ROWS, group_by=("month", "store"))
    assert judging.difference(got, want) == "数字が、集計 API の結果と違う"


def test_difference_期間が違う():
    got = sales(ROWS, period="2026-10")
    want = sales(ROWS, period="2026-11")
    assert judging.difference(got, want) == "period が 2026-10（期待は 2026-11）"


def test_difference_ほかが同じなら_数字の違い():
    other = sales([{**ROWS[0], "amount": 999}, ROWS[1]])
    assert judging.difference(other, sales(ROWS)) == "数字が、集計 API の結果と違う"


def test_problems_状態が_200_でない():
    case = {"expect": {"outcome": "answered"}}
    assert judging.problems(case, 500, {"code": "llm_error"}, None) == ["HTTP 500 llm_error"]
    assert judging.problems(case, 429, {}, None) == ["HTTP 429 "]


def test_problems_見本と同じなら_空():
    case = {"expect": {"outcome": "answered"}}
    body = answered(sales(list(reversed(ROWS))))
    assert judging.problems(case, 200, body, sales(ROWS)) == []


def test_problems_見本と違う():
    case = {"expect": {"outcome": "answered"}}
    other = sales([{**ROWS[0], "amount": 1}, ROWS[1]])
    assert judging.problems(case, 200, answered(other), sales(ROWS)) == ["数字が、集計 API の結果と違う"]


def test_problems_答えるはずが_断った():
    case = {"expect": {"outcome": "answered"}}
    body = answered(None, outcome="refused_no_data")
    assert judging.problems(case, 200, body, sales(ROWS)) == ["outcome が refused_no_data（期待は answered）", "結果がない"]


def test_problems_断るはずが_結果がある():
    case = {"expect": {"outcome": "refused_no_data"}}
    body = answered(sales(ROWS), outcome="refused_no_data")
    assert judging.problems(case, 200, body, None) == ["断りなのに結果がある"]


def test_problems_断りは_結果が無ければ_合格():
    case = {"expect": {"outcome": "refused_out_of_scope"}}
    assert judging.problems(case, 200, answered(None, outcome="refused_out_of_scope"), None) == []


def test_problems_見本の無い結果は_種類だけを確かめる():
    case = {"expect": {"outcome": "answered", "kind": "ranking"}}
    assert judging.problems(case, 200, answered({"kind": "ranking", "rows": [1]}), None) == []
    assert judging.problems(case, 200, answered({"kind": "sales", "rows": [1]}), None) == ["結果の種類が sales（期待は ranking）"]


def test_problems_返答文に含む語と_含まない語():
    case = {"expect": {"outcome": "clarify", "message_includes": ["どの店舗"], "message_excludes": ["エラー"]}}
    assert judging.problems(case, 200, answered(None, "どの店舗ですか", "clarify"), None) == []
    body = answered(None, "エラーです", "clarify")
    assert judging.problems(case, 200, body, None) == ["返答文に「どの店舗」がない", "返答文に「エラー」がある"]


def test_judge_合否と理由():
    case = {"expect": {"outcome": "answered"}}
    assert judging.judge(case, 200, answered(sales(ROWS)), sales(ROWS)) == (True, "")
    passed, reason = judging.judge(case, 200, answered(None, outcome="refused_no_data"), sales(ROWS))
    assert not passed
    assert reason == "outcome が refused_no_data（期待は answered）、結果がない"
