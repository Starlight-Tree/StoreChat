#!/usr/bin/env python3
"""会話の探索: AI が演じる利用者が手元の StoreChat と会話し、AI の審査役が項目ごとに判定する（docs/adr/0039-conversation-exploration.md）。

結果は MLflow の実験 storechat-conversations に、1 回の実行＝1 つの実行として残る（docs/adr/0054-mlflow-evals.md）。
run.sh から実行する（開発コンテナ）。AI は Gemini の無料キーで始める。Claude のキーがあれば、Gemini の上限に当たった後は Claude に切り替える
（次の実行は、また Gemini から）。鍵は環境変数から読み、表示も保存もしない。
使い方: simulate.py [--only S01,S03] [--repeat 3] [--max-turns 6] [--resume 20261214-180000]
"""
import argparse
import json
import os
import random
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from collections import Counter
from pathlib import Path

import mlflow

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from common import git_commit, tracking_uri  # noqa: E402

EXPERIMENT = "storechat-conversations"
# 手元（Auth エミュレーター）の「Google でログイン」と同じ、偽の Google アカウント（frontend/app/login/login-form.tsx の LOCAL_GOOGLE_ACCOUNT と同じ値。ADR-0029）
LOCAL_GOOGLE_ACCOUNT = json.dumps({"sub": "google-local", "email": "google-local@example.com", "email_verified": True})
GEMINI_MODEL = os.environ.get("SIM_MODEL", "gemini-3.5-flash-lite")
CLAUDE_MODEL = os.environ.get("SIM_CLAUDE_MODEL", "claude-haiku-5-5")
# 無料枠の 1 分あたりの上限に当たりにくいように、AI を呼ぶ間を空ける（秒）
PAUSE = float(os.environ.get("SIM_PAUSE", "4"))
# 費用の上限（円）。超えたら止める
YEN_CAP = float(os.environ.get("SIM_YEN_CAP", "300"))
YEN_PER_DOLLAR = 160
# claude-haiku-5-5 の単価（100 万トークンあたりのドル。10 万トークンまでの入力）
CLAUDE_INPUT_PRICE, CLAUDE_OUTPUT_PRICE = 0.10, 0.50
# 相手（アプリ）が Claude のときの 1 問の費用の見込み（円）
APP_CLAUDE_YEN = 0.1

USER_PROMPT = """あなたは、店舗分析チャットを使う利用者を演じます。相手はアプリで、あなたはアシスタントではありません。
人物像: {persona}
目的: {goal}

これまでの会話を読んで、この人物が次に打ちそうな 1 通を日本語で書きます。
- 短く、人が実際に打つ文にする。説明や前置きは付けない。
- 返事がそっけない・分からないときは、この人物らしく反応する（聞き直す、言い換える、あきらめるなど）。
- 画面のボタンは押せない。文章で話すだけ。
- 目的を果たしたか、これ以上続けないなら done を true にする（message は空でよい）。
JSON だけを返す: {{"message": "...", "done": false}}"""


def schema(properties):
    return {"type": "object", "properties": properties, "required": list(properties), "additionalProperties": False}


USER_SCHEMA = schema({"message": {"type": "string"}, "done": {"type": "boolean"}})
VERDICT_SCHEMA = schema({"verdict": {"type": "string", "enum": ["pass", "fail", "unknown"]}, "turn": {"type": "integer"}, "reason": {"type": "string"}})


class Stop(Exception):
    """続けられない（Gemini の上限で切り替え先がない、または費用の上限）。"""


class State:
    gemini_exhausted = False  # 利用者役・審査役
    app_on_claude = False  # 相手
    yen = 0.0
    tokens = {}  # API の URL ごとのログイン


def post(url, body, headers, timeout=90):
    request = urllib.request.Request(url, data=json.dumps(body).encode(), headers={"Content-Type": "application/json", **headers})
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, json.load(response)
    except urllib.error.HTTPError as error:
        try:
            return error.code, json.load(error)
        except ValueError:
            return error.code, {}
    except (urllib.error.URLError, TimeoutError) as error:
        return 0, {"error": str(error)}


def has_claude():
    return bool(os.environ.get("SIM_CLAUDE_KEY"))


def spend(yen):
    State.yen += yen
    if State.yen >= YEN_CAP:
        raise Stop(f"費用の上限 {YEN_CAP:.0f} 円に達しました")


def wait(attempt):
    """呼ぶ前に待つ。やり直しは、分ごとの上限を乗り切るまで、指数バックオフとゆらぎ（5 回で合計約 2 分半）。"""
    time.sleep(PAUSE if attempt == 0 else 10 * 2 ** (attempt - 1) * random.uniform(0.8, 1.2))


def gemini_request(system, text):
    url = f"https://generativelanguage.googleapis.com/v1beta/models/{GEMINI_MODEL}:generateContent"
    body = {
        "systemInstruction": {"parts": [{"text": system}]},
        "contents": [{"role": "user", "parts": [{"text": text}]}],
        "generationConfig": {"responseMimeType": "application/json"},
    }
    return post(url, body, {"x-goog-api-key": os.environ["STORECHAT_GEMINI_API_KEY"]})


def gemini(system, text):
    """Gemini に JSON で答えさせる。上限（429）が続いたら None を返す。"""
    status = 0
    for attempt in range(5):
        wait(attempt)
        status, answer = gemini_request(system, text)
        if status == 200:
            try:
                parts = answer["candidates"][0]["content"]["parts"]
                value = json.loads("".join(part.get("text", "") for part in parts))
                if isinstance(value, dict):
                    return value
            except (KeyError, IndexError, ValueError):
                pass
        elif status not in (0, 429, 500, 502, 503, 504):
            break
    if status == 429:
        return None
    raise RuntimeError(f"Gemini から答えを取れません（{GEMINI_MODEL}。HTTP {status}）")


def claude(system, text, output_schema):
    import anthropic  # 切り替えるときだけ要る

    client = anthropic.Anthropic(api_key=os.environ["SIM_CLAUDE_KEY"], timeout=90.0)
    response = client.messages.create(
        model=CLAUDE_MODEL,
        max_tokens=4000,
        system=system,
        messages=[{"role": "user", "content": text}],
        output_config={"effort": "low", "format": {"type": "json_schema", "schema": output_schema}},
    )
    spend((response.usage.input_tokens * CLAUDE_INPUT_PRICE + response.usage.output_tokens * CLAUDE_OUTPUT_PRICE) / 1_000_000 * YEN_PER_DOLLAR)
    if response.stop_reason != "end_turn":
        raise RuntimeError(f"Claude の答えが途中で終わりました（{response.stop_reason}）")
    return json.loads(next(block.text for block in response.content if block.type == "text"))


def llm(system, text, output_schema):
    """利用者役と審査役の呼び出し。(答え, 使ったモデル) を返す。"""
    if not State.gemini_exhausted:
        value = gemini(system, text)
        if value is not None:
            return value, GEMINI_MODEL
        State.gemini_exhausted = True
        print("Gemini の上限に当たりました（利用者役・審査役）", flush=True)
    if not has_claude():
        raise Stop("Gemini の上限に当たり、Claude のキーがありません")
    return claude(system, text, output_schema), CLAUDE_MODEL


def login(base):
    host = os.environ["FIREBASE_AUTH_EMULATOR_HOST"]
    status, body = post(
        f"http://{host}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any",
        {
            "postBody": f"id_token={urllib.parse.quote(LOCAL_GOOGLE_ACCOUNT)}&providerId=google.com",
            "requestUri": "http://localhost",
            "returnSecureToken": True,
            "returnIdpCredential": True,
        },
        {},
    )
    if status != 200:
        sys.exit(f"エミュレーターにログインできません: HTTP {status}")
    status, body = post(f"{base}/login", {"id_token": body["idToken"]}, {})
    if status != 200:
        sys.exit(f"ログインできません: HTTP {status}")
    return body["token"]


def chat_once(base, payload):
    if base not in State.tokens:
        State.tokens[base] = login(base)
    return post(f"{base}/chat", payload, {"Authorization": f"Bearer {State.tokens[base]}"})


def ask(question, conversation):
    """アプリに聞く。(返事, 相手のモデル) を返す。会話の引き継ぎは DB なので、途中で API を替えても続く。"""
    payload = {"question": question[:500]}
    if conversation:
        payload["conversation_id"] = conversation
    status = 0
    if not State.app_on_claude:
        for attempt in range(5):
            wait(attempt)
            status, body = chat_once(os.environ["SIM_API_URL"], payload)
            if status == 200:
                return body, "gemini"
        # アプリの失敗が上限のせいかは、同じモデルを直接 1 回呼んで確かめる
        if gemini_request("JSON を返す", "{}")[0] != 429:
            return {"outcome": "error", "message": f"HTTP {status}", "conversation_id": conversation}, "gemini"
        State.app_on_claude = True
        print("Gemini の上限に当たりました（相手）", flush=True)
    base = os.environ.get("SIM_CLAUDE_API_URL")
    if not base:
        raise Stop("Gemini の上限に当たり、Claude のキーがありません")
    time.sleep(PAUSE)
    status, body = chat_once(base, payload)
    spend(APP_CLAUDE_YEN)
    if status != 200:
        return {"outcome": "error", "message": f"HTTP {status}", "conversation_id": conversation}, "claude"
    return body, "claude"


def conditions(result):
    """結果の条件だけを残す（行の数字は除く）。"""
    if not result:
        return None
    return {key: value for key, value in result.items() if key in ("group_by", "period", "compare_period", "conditions") or not isinstance(value, (list, dict))}


def transcript(turns, with_conditions):
    lines = []
    for number, turn in enumerate(turns, 1):
        lines.append(f"{number}. 利用者: {turn['question']}")
        reply = f"   アプリ: {turn['message']}"
        if turn["result"]:
            if with_conditions or "conditions" in turn["result"]:
                reply += f"（結果: {json.dumps(turn['result'], ensure_ascii=False)}）"
            else:
                reply += "（表とグラフが表示された）"
        lines.append(reply)
    return "\n".join(lines)


def rubric():
    common, *sections = (HERE / "rubric.md").read_text(encoding="utf-8").split("\n## 項目 ")
    items = {section.split(":", 1)[0]: section for section in sections}
    return common, items


def converse(scenario, max_turns):
    turns, conversation, question, asked_by = [], None, scenario["first"], "台本"
    system = USER_PROMPT.format(persona=scenario["persona"], goal=scenario["goal"])
    while question and len(turns) < max_turns:
        reply, app_model = ask(question, conversation)
        conversation = reply.get("conversation_id") or conversation
        turns.append({"question": question, "outcome": reply.get("outcome"), "message": reply.get("message", ""),
                      "result": conditions(reply.get("result")), "app_model": app_model, "user_model": asked_by})
        if len(turns) == max_turns:
            break
        following, asked_by = llm(system, transcript(turns, False), USER_SCHEMA)
        question = "" if following.get("done") else str(following.get("message", "")).strip()
    return turns


def report(run):
    names = list(run["items"])
    lines = [f"# 会話の探索 {run['started']}", "", f"コミット {run['commit']} ／ Claude の費用の見込み {run['claude_yen']:.0f} 円", "",
             "| 会話 | 往復 | 相手のモデル | " + " | ".join(names) + " |", "|---|---|---|" + "---|" * len(names)]
    for conversation in run["conversations"]:
        marks = [conversation["verdicts"][name]["verdict"] for name in names]
        models = "・".join(sorted({turn["app_model"] for turn in conversation["turns"]}))
        lines.append(f"| {conversation['id']} | {len(conversation['turns'])} | {models} | " + " | ".join(marks) + " |")
    lines += ["", "## 不合格", ""]
    for conversation in run["conversations"]:
        for name in names:
            verdict = conversation["verdicts"][name]
            if verdict["verdict"] == "fail":
                lines.append(f"- {conversation['id']} {name}（{verdict.get('turn')} 往復目）: {verdict.get('reason')}")
    lines += ["", "## 会話", ""]
    for conversation in run["conversations"]:
        lines += [f"### {conversation['id']}", "", "```", transcript(conversation["turns"], True), "```", ""]
    return "\n".join(lines) + "\n"


def save(run):
    """途中経過を、今の MLflow の実行に書く（会話ごと。止まっても残り、再開できる）。"""
    done = len(run["conversations"])
    mlflow.log_dict(run, "run.json")
    mlflow.log_text(report(run), "report.md")
    mlflow.log_metric("conversations", done, step=done)
    mlflow.log_metric("claude_yen", run["claude_yen"], step=done)
    for item in run["items"]:
        counts = Counter(conversation["verdicts"][item]["verdict"] for conversation in run["conversations"])
        for verdict in ("pass", "fail", "unknown"):
            mlflow.log_metric(f"{verdict}/{item}", counts[verdict], step=done)


def find_run(experiment_id, stamp):
    found = mlflow.search_runs([experiment_id], filter_string=f"tags.mlflow.runName = '{stamp}'", output_format="list")
    return found[0].info.run_id if found else None


def main():
    options = argparse.ArgumentParser()
    options.add_argument("--only", default="")
    options.add_argument("--repeat", type=int, default=1)
    options.add_argument("--max-turns", type=int, default=6)
    options.add_argument("--resume", default="", help="途中で止まった実行の番号。終わった会話は飛ばす")
    args = options.parse_args()

    scenarios = json.loads((HERE / "scenarios.json").read_text(encoding="utf-8"))
    if args.only:
        scenarios = [scenario for scenario in scenarios if scenario["id"] in args.only.split(",")]
    common, items = rubric()

    mlflow.set_tracking_uri(tracking_uri())
    experiment = mlflow.set_experiment(EXPERIMENT)
    run_id = None
    if args.resume:
        run_id = find_run(experiment.experiment_id, args.resume)
        if not run_id:
            sys.exit(f"再開する実行がありません: {args.resume}")
        run = mlflow.artifacts.load_dict(f"runs:/{run_id}/run.json")
    else:
        run = {"started": time.strftime("%Y%m%d-%H%M%S"), "commit": git_commit(), "items": list(items), "claude_yen": 0, "conversations": []}
    stamp = run["started"]
    State.yen = run["claude_yen"]
    finished = {conversation["id"] for conversation in run["conversations"]}
    stopped = None
    with mlflow.start_run(run_id=run_id, run_name=None if run_id else stamp, experiment_id=experiment.experiment_id) as active:
        if not run_id:
            mlflow.set_tags({"kind": "conversations", "commit": run["commit"], "started": stamp})
            mlflow.log_params({"scenarios": args.only or "all", "repeat": args.repeat, "max_turns": args.max_turns})
        mlflow.set_tag("stopped", "")
        # 1 件も終わらずに止まっても再開できるように、先に書く
        save(run)
        try:
            for scenario in scenarios:
                for number in range(1, args.repeat + 1):
                    name = scenario["id"] if args.repeat == 1 else f"{scenario['id']}-{number}"
                    if name in finished:
                        continue
                    turns = converse(scenario, args.max_turns)
                    verdicts = {}
                    for item, section in items.items():
                        text = f"利用者の目的: {scenario['goal']}\n\n{transcript(turns, True)}"
                        value, judged_by = llm(f"{common}\n## 項目 {section}", text, VERDICT_SCHEMA)
                        if value.get("verdict") not in ("pass", "fail", "unknown"):
                            value = {"verdict": "unknown", "turn": 0, "reason": "判定の形が違う"}
                        verdicts[item] = {**value, "model": judged_by}
                    run["conversations"].append({"id": name, "turns": turns, "verdicts": verdicts})
                    run["claude_yen"] = State.yen
                    # 途中で止まっても残るように、会話ごとに書く
                    save(run)
                    print(f"{name}: {len(turns)} 往復 " + " ".join(f"{item}={verdicts[item]['verdict']}" for item in items), flush=True)
        except Stop as reason:
            stopped = reason
            mlflow.set_tag("stopped", str(reason))
        where = f"{tracking_uri().rstrip('/')}/#/experiments/{experiment.experiment_id}/runs/{active.info.run_id}"
    if stopped:
        print(f"止まりました: {stopped}。続きは --resume {stamp}", flush=True)
        sys.exit(2)
    print(f"結果: {where}")


if __name__ == "__main__":
    main()
