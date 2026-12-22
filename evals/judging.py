"""質問の評価の判定。期待と、API の答えを比べる（N-01・N-02。docs/adr/0054-mlflow-evals.md）。

MLflow に移す前の evals/run.py にあった関数を、そのまま移したもの（evals/tests/test_judging.py が、振る舞いを固定している）。
"""
import json

# 合格は 90% 以上（非機能要件 N-02）
THRESHOLD = 0.9
# 答えた質問の、結果の見本を取る API。質問ごとに expect.reference で変える
DEFAULT_REFERENCE = "/sales?group_by=month,store"


def comparable(result):
    """順番が違っても同じ結果とみなす形にする（売上の切り口と行の順は、AI の選び方で変わる）。"""
    if result.get("kind") != "sales":
        return result
    rows = sorted(json.dumps(row, sort_keys=True, ensure_ascii=False) for row in result["rows"])
    return {**result, "group_by": sorted(result["group_by"]), "rows": rows}


def difference(result, reference):
    """結果が見本と違うときの、違いの説明。"""
    if result.get("kind") != reference.get("kind"):
        return f"結果の種類が {result.get('kind')}（期待は {reference.get('kind')}）"
    for key in ("group_by", "compare", "period", "month"):
        got, want = result.get(key), reference.get(key)
        if key == "group_by" and got and want:
            got, want = sorted(got), sorted(want)
        if got != want:
            return f"{key} が {got}（期待は {want}）"
    return "数字が、集計 API の結果と違う"


def problems(case, status, body, reference):
    """期待と違う点の一覧。空なら合格。"""
    if status != 200:
        return [f"HTTP {status} {body.get('code', '')}"]
    expect = case["expect"]
    found = []
    if body.get("outcome") != expect["outcome"]:
        found.append(f"outcome が {body.get('outcome')}（期待は {expect['outcome']}）")
    result = body.get("result")
    if expect["outcome"] != "answered":
        if result is not None:
            found.append("断りなのに結果がある")
    elif result is None:
        found.append("結果がない")
    elif "kind" in expect:  # 見本の API がない結果は、種類だけを確かめる
        if result.get("kind") != expect["kind"]:
            found.append(f"結果の種類が {result.get('kind')}（期待は {expect['kind']}）")
    elif comparable(result) != comparable(reference):
        found.append(difference(result, reference))
    message = body.get("message", "")
    found += [f"返答文に「{word}」がない" for word in expect.get("message_includes", []) if word not in message]
    found += [f"返答文に「{word}」がある" for word in expect.get("message_excludes", []) if word in message]
    return found


def judge(case, status, body, reference):
    """(合格か, 理由)。理由は、違う点を「、」でつないだもの。合格なら空。"""
    found = problems(case, status, body, reference)
    return not found, "、".join(found)
