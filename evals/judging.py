"""質問の評価の判定。期待と、API の答えを比べる（N-01・N-02。docs/adr/0054-mlflow-evals.md）。

MLflow に移す前の evals/run.py にあった関数を、そのまま移したもの（evals/tests/test_judging.py が、振る舞いを固定している）。
"""
import json
import re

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


def number(text):
    """表の値を数にする。桁の区切りと単位は外す。数でなければ None。"""
    try:
        return float(re.sub(r"[,\s%円人回件個日]", "", text))
    except ValueError:
        return None


def cell_matches(want, cell):
    """表の 1 つの値が、正解の値と合うか。正解は、数・割合（"3.09%"。答えは 0.0309 でもよい）・呼び名（"|" で区切ったどれか）。"""
    if isinstance(want, str) and not want.endswith("%"):
        return any(cell == name or (len(name) > 1 and name in cell) for name in want.split("|"))
    got = number(cell)
    if got is None:
        return False
    if isinstance(want, str):
        ratio = float(want[:-1])
        return abs(got - ratio) <= 0.06 or abs(got * 100 - ratio) <= 0.06
    return abs(got - want) <= max(0.06, abs(want) * 1e-6)


def explored_problems(result, expect, truth):
    """調べた表（docs/adr/0072-bigquery-fallback.md）が、正解と違う点の一覧。正解の 1 行の値が、答えの表の 1 行にそろっていること。"""
    if not truth:
        return ["正解の行がない"]
    found = []
    period = [result["period"]["from"], result["period"]["to"]]
    if "period" in expect and period != expect["period"]:
        found.append(f"期間が {'〜'.join(period)}（期待は {'〜'.join(expect['period'])}）")
    fits = [[i for i, row in enumerate(result["rows"]) if all(any(cell_matches(want, cell) for cell in row) for want in wanted)] for wanted in truth]
    taken = {}  # 答えの行 → 正解の行。同じ行を、2 つの正解に使わない

    def take(wanted, seen):
        for row in fits[wanted]:
            if row not in seen:
                seen.add(row)
                if row not in taken or take(taken[row], seen):
                    taken[row] = wanted
                    return True
        return False

    missing = ["・".join(map(str, truth[i])) for i in range(len(truth)) if not take(i, set())]
    return found + [f"正解の行（{row}）が、答えの表にない" for row in missing]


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
        elif "truth" in expect:
            found += explored_problems(result, expect, reference)
        if expect.get("verified") is False and result.get("verified_question"):  # 見本と違う集計に、確かめ済みが付いた（ADR-0075）
            found.append(f"「{result['verified_question']}」で確かめ済みになった")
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
