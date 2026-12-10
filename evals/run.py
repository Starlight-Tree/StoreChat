#!/usr/bin/env python3
"""evals: 質問をチャット API に送り、期待どおりの集計（または断り）になった割合を出す。

合格は 90% 以上（非機能要件 N-02）。数字が、集計 API の結果と一致することも確かめる（N-01）。
接続先とログインは、環境変数 EVAL_API_URL・EVAL_EMAIL・EVAL_PASSWORD。scripts/evals.sh から実行する。
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

THRESHOLD = 0.9
CASES = Path(__file__).resolve().parent / "cases.json"


def call(url, body=None, token=None):
    """API を呼び、(状態コード, 本文) を返す。"""
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(url, data=data, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=90) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as error:
        try:
            return error.code, json.load(error)
        except json.JSONDecodeError:
            return error.code, {}


def amounts(result):
    """結果の行を、(月, 店舗) -> 売上額 にする。"""
    return {(row.get("month"), row.get("store_id")): row["sales_amount"] for row in result["rows"]}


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
    else:
        if sorted(result.get("group_by", [])) != sorted(expect["group_by"]):
            found.append(f"切り口が {result.get('group_by')}")
        if result.get("period") != reference["period"]:
            found.append(f"期間が {result.get('period')}")
        elif amounts(result) != amounts(reference):
            found.append("数字が、集計 API の結果と違う")
    message = body.get("message", "")
    found += [f"返答文に「{word}」がない" for word in expect.get("message_includes", []) if word not in message]
    found += [f"返答文に「{word}」がある" for word in expect.get("message_excludes", []) if word in message]
    return found


def main():
    base = os.environ["EVAL_API_URL"].rstrip("/")
    status, login = call(f"{base}/login", {"email": os.environ["EVAL_EMAIL"], "password": os.environ["EVAL_PASSWORD"]})
    if status != 200:
        sys.exit(f"ログインできません: HTTP {status}")
    token = login["token"]
    status, reference = call(f"{base}/sales?group_by=month,store", token=token)
    if status != 200:
        sys.exit(f"集計 API が失敗しました: HTTP {status}")

    cases = json.loads(CASES.read_text(encoding="utf-8"))
    passed, slowest = 0, 0.0
    for case in cases:
        started = time.monotonic()
        status, body = call(f"{base}/chat", {"question": case["question"]}, token)
        elapsed = time.monotonic() - started
        slowest = max(slowest, elapsed)
        found = problems(case, status, body, reference)
        passed += not found
        detail = f"  -> {'、'.join(found)}" if found else ""
        print(f"{'NG' if found else 'OK'} {case['id']} {elapsed:4.1f}s {case['question']}{detail}")

    rate = passed / len(cases)
    print(f"\n合格 {passed}/{len(cases)}（{rate:.0%}。基準 {THRESHOLD:.0%}）、いちばん遅い回答 {slowest:.1f} 秒")
    sys.exit(0 if rate >= THRESHOLD else 1)


if __name__ == "__main__":
    main()
