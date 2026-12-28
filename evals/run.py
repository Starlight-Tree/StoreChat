#!/usr/bin/env python3
"""evals: 質問をチャット API に送り、期待どおりの集計（または断り）になった割合を出す。

MLflow の評価（mlflow.genai.evaluate）で流し、結果は MLflow の実験 storechat-questions に残る（docs/adr/0054-mlflow-evals.md）。
合格は 90% 以上（非機能要件 N-02）。数字が、集計 API の結果と一致することも確かめる（N-01）。判定は judging.py。
接続先は、環境変数 EVAL_API_URL・FIREBASE_AUTH_EMULATOR_HOST。記録先は MLFLOW_TRACKING_URI（既定は scripts/mlflow.sh のサーバー）。
scripts/evals.sh から実行する。ログインは Identity Platform（docs/adr/0029-identity-platform-login.md）。
一部の質問だけを確かめるときは、EVAL_ONLY=Q-21,Q-24 のように番号を指定する。
用意した集計で答えられない質問（docs/adr/0072-bigquery-fallback.md）は、EVAL_CASES=explorations.json で、10 問を 3 回ずつ流す。API に DATA_AGENT（調べる AI）の設定が要る。
聞くたびに SQL が変わるため。誤答が 1 つでもあれば不合格にする（docs/adr/0074-explore-twice.md）。
採用した SQL を見本に付けた評価（docs/adr/0075-adopted-queries.md）は、EVAL_CASES=adoptions.json で流す。explorations.json の質問のうち、
正しく答えたものを先に採用し、その 10 問と、月だけが違う質問・似ているが集計が違う質問を 3 回ずつ聞く。採用は、終わりに取り消す。
正解は、expect.truth の SQL を、アプリの DB（環境変数 DATABASE_URL）に流して出す。
続きの質問（直前の質問を引き継ぐか）は、EVAL_CASES=followups.json で、台本つきの質問を流す（"after" が最初の質問、"question" が続き）。
無料の Gemini で流すときは EVAL_AI=gemini、1 問を何回も流すときは EVAL_ROUNDS=3（全部合ったものだけ合格。docs/adr/0084-verified-questions.md）。
既定は Claude で 1 回。Gemini の結果は、別の実験 storechat-questions-gemini に残す（docs/eval-results.md には載せない）。
覚えている設定（docs/adr/0077-remembered-answers.md）は、1 問ごとに消してから聞く。"remember" があれば、消したあとに、その質問を別の会話で順に聞いて、覚えさせる。
"""
import json
import os
import queue
import subprocess
import sys
import threading
import time
from pathlib import Path

# MLflow を読む前に決める。評価の前の「試しの 1 問」は止める（有効のままだと、最初の質問が 2 回送られ、本物の API では費用になる）
os.environ.setdefault("MLFLOW_GENAI_EVAL_SKIP_TRACE_VALIDATION", "true")

import mlflow
from mlflow.entities import Feedback
from mlflow.genai import evaluate, scorer

from common import HERE, call, forget_preferences, git_commit, login, tracking_uri
from judging import DEFAULT_REFERENCE, THRESHOLD, judge

EXPERIMENT = "storechat-questions"
PASS_NAME = "matches_expectation"
ADOPT_TRIES = 3  # 採用する前に、正しい答えが出るまで聞く回数
# 同時に流す質問の数。同じ数の利用者に分ける（docs/adr/0054-mlflow-evals.md の「同時に流す数」）。
# 増やすときは、CI の費用の上限（.github/workflows/questions-eval.yml の EVAL_DAILY_YEN）と一緒に決める。待っている質問は、1 問を仮の 20 円で数える
WORKERS = 2
EXPLORE_ROUNDS = 3  # 調べる答えを、1 問につき何回流すか（docs/adr/0074-explore-twice.md）
BUSY_WAITS = (15, 30, 60)  # 無料の Gemini が混んでいるとき（502）に、聞き直すまで待つ秒

# 質問ごとの答え（状態コード・本文・かかった秒）。評価のあとに、1 問ずつの結果を出すために取っておく
ANSWERS = {}
LOCK = threading.Lock()


def explored(case):
    """調べる AI が答える質問か。"""
    return case["expect"].get("kind") == "exploration"


def rounds(cases, times=1):
    """流す順の一覧。調べる答えは EXPLORE_ROUNDS 回、ほかは times 回。2 回目からは X-05#2 のような番号を付けて足す。"""
    count = [EXPLORE_ROUNDS if explored(case) else times for case in cases]
    again = [{**case, "id": f"{case['id']}#{n}"} for n in range(2, max(count, default=1) + 1) for case, all_rounds in zip(cases, count) if n <= all_rounds]
    return cases + again


def settings():
    """環境変数 EVAL_AI（claude か gemini）と EVAL_ROUNDS（1 問を流す回数）。"""
    ai, times = os.environ.get("EVAL_AI") or "claude", os.environ.get("EVAL_ROUNDS") or "1"
    if ai not in ("claude", "gemini"):
        sys.exit(f"EVAL_AI は claude か gemini です: {ai}")
    if not times.isdecimal() or int(times) < 1:
        sys.exit(f"EVAL_ROUNDS は 1 以上の数です: {times}")
    return ai, int(times)


def verdicts(cases, references):
    """採点の単位ごとの合否。調べる答えは 1 回ずつ、ほかは 1 問ずつ（流した回が全部合ったものだけ合格）。"""
    found = {}
    for case in cases:
        ok, _ = judge(case, *ANSWERS[case["id"]][:2], references.get(case["id"]))
        unit = case["id"] if explored(case) else case["id"].split("#")[0]
        found[unit] = found.get(unit, True) and ok
    return found


def adopt(base, token, cases, references):
    """cases を 1 問ずつ調べ、正しく答えた SQL を採用する。採用した質問の番号を返す。期間を入れ替えられない SQL は飛ばす。"""
    predict, adopted = make_predict(base, [token]), []
    for case in cases:
        for _ in range(ADOPT_TRIES):
            answer = predict(f"採用 {case['id']}", case["question"])
            if judge(case, answer["status"], answer["body"], references[case["id"]])[0]:
                status, body = call(f"{base}/explorations/{answer['body']['answer_id']}/review", {"review": "adopted"}, token, "PUT")
                if status == 204:
                    adopted.append(answer["body"]["answer_id"])
                print(f"採用 {case['id']} {case['question']}: {'した' if status == 204 else body.get('message', status)}", flush=True)
                break
        else:
            print(f"採用 {case['id']} {case['question']}: 正しい答えが出なかった", flush=True)
    return adopted


def wait(seconds):
    time.sleep(seconds)


def truth_rows(sql):
    """手で書いた正解の SQL をアプリの DB に流し、行ごとの値の一覧を返す。"""
    wrapped = f"SELECT coalesce(json_agg(row_to_json(t)), '[]') FROM ({sql}) t"
    done = subprocess.run(["psql", os.environ["DATABASE_URL"], "-At", "-v", "ON_ERROR_STOP=1", "-c", wrapped], capture_output=True, text=True)
    if done.returncode != 0:
        sys.exit(f"正解の SQL が失敗しました: {done.stderr.strip()}")
    return [list(row.values()) for row in json.loads(done.stdout)]


def make_predict(base, tokens, ai="claude"):
    """質問を送る関数を返す。空いている利用者（tokens の 1 つ）で聞き、同じ利用者の質問は重ねない（覚えた設定が混ざらないように）。"""
    waits = BUSY_WAITS if ai == "gemini" else ()  # 有料の Claude では、聞き直さない
    free = queue.SimpleQueue()
    for token in tokens:
        free.put(token)

    def predict(case_id, question, after=None, remember=None):
        token = free.get()
        try:
            return ask(token, case_id, question, after, remember)
        finally:
            free.put(token)

    def send(token, payload):
        """質問を 1 つ送り、(状態コード, 本文, かかった秒) を返す。混んでいて答えられなければ、少し待って聞き直す。"""
        for seconds in (*waits, None):
            started = time.monotonic()
            status, body = call(f"{base}/chat", payload, token)
            if status != 502 or seconds is None:
                return status, body, time.monotonic() - started
            wait(seconds)

    def ask(token, case_id, question, after, remember):
        """質問を API に送る。"after" があれば、先に別の質問をして、同じ会話で聞く。"""
        forget_preferences(base, token)
        teaching = {}
        for told in remember or []:
            _, taught, _ = send(token, {"question": told, **teaching})
            teaching = {"conversation_id": taught.get("conversation_id")}
        payload = {"question": question}
        if after is not None:
            _, before, _ = send(token, {"question": after})
            payload["conversation_id"] = before.get("conversation_id")
        status, body, seconds = send(token, payload)
        if status == 200 and body.get("can_explore"):  # 画面と同じに、断りに続けて調べる。調べられなければ、断りのまま
            started = time.monotonic()
            explored, answer = call(f"{base}/chat/explore", {key: body[key] for key in ("conversation_id", "answer_id")}, token)
            body = answer if explored == 200 else body
            seconds += time.monotonic() - started
        with LOCK:
            ANSWERS[case_id] = (status, body, seconds)
        return {"status": status, "body": body, "seconds": seconds}

    return predict


@scorer(name=PASS_NAME)
def matches_expectation(outputs, expectations):
    """期待どおりの答えか（N-01・N-02）。理由は、違う点の一覧。"""
    expect = {key: value for key, value in expectations.items() if key != "reference"}
    passed, reason = judge({"expect": expect}, outputs["status"], outputs["body"], expectations.get("reference"))
    return Feedback(value=passed, rationale=reason)


@scorer(name="answer_seconds", aggregations=["mean", "p90", "max"])
def answer_seconds(outputs):
    """答えが返るまでの秒。"""
    return Feedback(value=float(outputs["seconds"]))


def dataset(cases, references):
    """MLflow の評価データにする。期待の値に None は入れられないので、無いものは書かない。"""
    rows = []
    for case in cases:
        inputs = {"case_id": case["id"], "question": case["question"]}
        for key in ("after", "remember"):
            if key in case:
                inputs[key] = case[key]
        expectations = dict(case["expect"])
        if references.get(case["id"]) is not None:
            expectations["reference"] = references[case["id"]]
        rows.append({"inputs": inputs, "expectations": expectations})
    return rows


def main():
    ai, times = settings()
    base = os.environ["EVAL_API_URL"].rstrip("/")
    cases_file = Path(HERE / os.environ.get("EVAL_CASES", "cases.json"))
    token = login(base)
    cases = json.loads(cases_file.read_text(encoding="utf-8"))
    examples = json.loads((cases_file.parent / "explorations.json").read_text(encoding="utf-8")) if cases_file.name == "adoptions.json" else []
    cases = examples + cases
    if only := os.environ.get("EVAL_ONLY"):
        cases = [case for case in cases if case["id"] in only.split(",")]
    count = len(cases)
    cases = rounds(cases, times)

    # 見本は、質問を送る前にまとめて取る（AI を呼ばないので、費用はかからない）
    references = {}
    for case in cases:
        if "truth" in case["expect"]:
            references[case["id"]] = truth_rows(case["expect"]["truth"])
        if case["expect"]["outcome"] != "answered" or "kind" in case["expect"]:
            continue
        path = case["expect"].get("reference", DEFAULT_REFERENCE)
        status, references[case["id"]] = call(base + path, token=token)
        if status != 200:
            sys.exit(f"集計 API が失敗しました: {path} HTTP {status}")

    # 調べる答えは、1 人目だけで 1 問ずつ流す（1 問の中で 2 回同時に調べている。採用できるのも 1 人目だけ）
    others = [] if any(map(explored, cases)) else [login(base, f"google-eval-{n}") for n in range(2, WORKERS + 1)]
    adopted = adopt(base, token, examples, references)
    try:
        measure(base, [token, *others], cases_file, cases, count, references, ai, times)
    finally:
        for answer_id in adopted:
            call(f"{base}/explorations/{answer_id}/review", {"review": "pending"}, token, "PUT")


def measure(base, tokens, cases_file, cases, count, references, ai, times):
    """cases を、利用者（tokens）の数ずつ同時に流して採点し、MLflow に残す。基準に届かなければ、終了コード 1 で終わる。"""
    os.environ["MLFLOW_GENAI_EVAL_MAX_WORKERS"] = str(len(tokens))
    mlflow.set_tracking_uri(tracking_uri())
    mlflow.set_experiment(EXPERIMENT if ai == "claude" else f"{EXPERIMENT}-{ai}")
    commit = git_commit()
    with mlflow.start_run(run_name=f"{cases_file.name}@{commit}"):
        mlflow.set_tags({"commit": commit, "kind": "questions"})
        mlflow.log_params({"cases": cases_file.name, "count": count, "threshold": THRESHOLD, "only": os.environ.get("EVAL_ONLY", ""), "ai": ai, "rounds": times})
        evaluate(data=dataset(cases, references), scorers=[matches_expectation, answer_seconds], predict_fn=make_predict(base, tokens, ai))
        units = verdicts(cases, references)
        rate = sum(units.values()) / len(units)
        mlflow.log_metric("pass_rate", rate)

        # 断りは誤答に数えない。間違った数字を出すことだけを、別に数える
        wrong = sum(explored(case) and ANSWERS[case["id"]][1].get("outcome") == "answered"
                    and not judge(case, *ANSWERS[case["id"]][:2], references.get(case["id"]))[0] for case in cases)
        mlflow.log_metric("wrong_answers", wrong)

    slowest = 0.0
    for case in cases:
        status, body, seconds = ANSWERS[case["id"]]
        ok, reason = judge(case, status, body, references.get(case["id"]))
        slowest = max(slowest, seconds)
        detail = f"  -> {reason}" if reason else ""
        print(f"{'OK' if ok else 'NG'} {case['id']} {seconds:4.1f}s {case['question']}{detail}")
    mistakes = f"、誤答 {wrong}" if any(map(explored, cases)) else ""
    if verified := [case["id"] for case in cases if (ANSWERS[case["id"]][1].get("result") or {}).get("verified_question")]:
        print(f"\n確かめ済みで答えた {len(verified)}/{len(cases)}: {' '.join(verified)}")
    each = f"（1 問を {times} 回ずつ。{times} 回とも合ったものだけ合格）" if times > 1 else ""
    print(f"\n合格 {sum(units.values())}/{len(units)}（{rate:.0%}。基準 {THRESHOLD:.0%}）{each}{mistakes}、いちばん遅い回答 {slowest:.1f} 秒")
    sys.exit(0 if rate >= THRESHOLD and wrong == 0 else 1)


if __name__ == "__main__":
    main()
