#!/usr/bin/env python3
"""evals: 質問をチャット API に送り、期待どおりの集計（または断り）になった割合を出す。

合格は 90% 以上（非機能要件 N-02）。数字が、集計 API の結果と一致することも確かめる（N-01）。
接続先は、環境変数 EVAL_API_URL・FIREBASE_AUTH_EMULATOR_HOST。scripts/evals.sh から実行する。
ログインは Identity Platform（docs/adr/0029-identity-platform-login.md）。手元の「Google でログイン」と同じ偽の Google アカウント
（google-local@example.com。パスワードはない）で、Auth エミュレーターから ID トークンを作ってから、API に送る。
一部の質問だけを確かめるときは、EVAL_ONLY=Q-21,Q-24 のように番号を指定する。
続きの質問（直前の質問を引き継ぐか）は、EVAL_CASES=followups.json で、台本つきの 10 本を流す（"after" が最初の質問、"question" が続き）。
"""
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

THRESHOLD = 0.9
# 手元（Auth エミュレーター）の「Google でログイン」と同じ、偽の Google アカウント。エミュレーターは、署名のない ID トークンを受け付ける
# （frontend/app/login/login-form.tsx の LOCAL_GOOGLE_ACCOUNT と同じ値。ADR-0029）
LOCAL_GOOGLE_ACCOUNT = json.dumps({"sub": "google-local", "email": "google-local@example.com", "email_verified": True})
# 質問の一覧。続きの質問の台本（followups.json。T-168）を流すときは、EVAL_CASES=followups.json
CASES = Path(__file__).resolve().parent / os.environ.get("EVAL_CASES", "cases.json")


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


def mint_id_token():
    """Auth エミュレーターに、偽の Google アカウントでログインし、ID トークンを返す。"""
    host = os.environ["FIREBASE_AUTH_EMULATOR_HOST"]
    status, body = call(
        f"http://{host}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any",
        {
            "postBody": f"id_token={urllib.parse.quote(LOCAL_GOOGLE_ACCOUNT)}&providerId=google.com",
            "requestUri": "http://localhost",
            "returnSecureToken": True,
            "returnIdpCredential": True,
        },
    )
    if status != 200:
        sys.exit(f"エミュレーターにログインできません: HTTP {status}")
    return body["idToken"]


def main():
    base = os.environ["EVAL_API_URL"].rstrip("/")
    id_token = mint_id_token()
    status, login = call(f"{base}/login", {"id_token": id_token})
    if status != 200:
        sys.exit(f"ログインできません: HTTP {status}")
    token = login["token"]
    cases = json.loads(CASES.read_text(encoding="utf-8"))
    if only := os.environ.get("EVAL_ONLY"):
        cases = [case for case in cases if case["id"] in only.split(",")]

    # 見本は、質問を送る前にまとめて取る（AI を呼ばないので、費用はかからない）
    references = {}
    for case in cases:
        if case["expect"]["outcome"] != "answered" or "kind" in case["expect"]:
            continue
        path = case["expect"].get("reference", DEFAULT_REFERENCE)
        status, references[case["id"]] = call(base + path, token=token)
        if status != 200:
            sys.exit(f"集計 API が失敗しました: {path} HTTP {status}")

    passed, slowest = 0, 0.0
    for case in cases:
        payload = {"question": case["question"]}
        if "after" in case:  # 先に別の質問をしてから、同じ会話で聞く
            _, before = call(f"{base}/chat", {"question": case["after"]}, token)
            payload["conversation_id"] = before.get("conversation_id")
        started = time.monotonic()
        status, body = call(f"{base}/chat", payload, token)
        elapsed = time.monotonic() - started
        slowest = max(slowest, elapsed)
        found = problems(case, status, body, references.get(case["id"]))
        passed += not found
        detail = f"  -> {'、'.join(found)}" if found else ""
        print(f"{'NG' if found else 'OK'} {case['id']} {elapsed:4.1f}s {case['question']}{detail}")

    rate = passed / len(cases)
    print(f"\n合格 {passed}/{len(cases)}（{rate:.0%}。基準 {THRESHOLD:.0%}）、いちばん遅い回答 {slowest:.1f} 秒")
    sys.exit(0 if rate >= THRESHOLD else 1)


if __name__ == "__main__":
    main()
