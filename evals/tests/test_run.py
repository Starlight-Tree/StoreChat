"""質問の評価（evals/run.py）を、偽の API で流す（docs/adr/0054-mlflow-evals.md）。

本物の AI は呼ばない。確かめること: 質問を余分に送らない（本物の API では費用になる）・合否が MLflow の実行に残る・終了コードが基準（90%）で決まる。
"""
import json
import threading
import time
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import mlflow
import pytest

import run

ROWS = [{"month": "2026-10", "store": 1, "amount": 100}, {"month": "2026-10", "store": 2, "amount": 200}]
SALES = {"kind": "sales", "group_by": ["month", "store"], "rows": ROWS}
WRONG = {**SALES, "rows": [{**ROWS[0], "amount": 999}, ROWS[1]]}


class FakeApi(BaseHTTPRequestHandler):
    """ログイン・チャット・集計の見本を返す偽の API（Auth エミュレーターも兼ねる）。"""

    chats = []  # 受け取った /chat の本文
    answers = {}  # 質問 → チャットの返事。一覧なら、聞かれるたびに前から 1 つずつ。数なら、その状態コードの失敗
    log = []  # 覚えている設定の変更と、質問を、受け取った順に（利用者のトークンと一緒に）
    asking = []  # 答えを待っている質問の、利用者のトークン
    most = 0  # 同時に待っていた質問の、いちばん多い数
    lock = threading.Lock()

    def log_message(self, *args):
        pass

    def reply(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data) if status != 204 else 0))
        self.end_headers()
        if status != 204:
            self.wfile.write(data)

    def user(self):
        return self.headers["Authorization"].removeprefix("Bearer ")

    def do_GET(self):
        self.reply(200, SALES) if self.path.startswith("/sales") else self.reply(404, {})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path.startswith("/identitytoolkit.googleapis.com/"):
            account = json.loads(urllib.parse.parse_qs(body["postBody"])["id_token"][0])
            return self.reply(200, {"idToken": account["email"]})
        if self.path == "/login":
            first = body["id_token"] == "google-local@example.com"
            return self.reply(200, {"token": "fake-token" if first else f"fake-token {body['id_token']}"})
        with FakeApi.lock:
            FakeApi.chats.append(body)
            FakeApi.log.append((self.user(), body["question"]))
            assert self.user() not in FakeApi.asking, "同じ利用者の質問が重なった"
            FakeApi.asking.append(self.user())
            FakeApi.most = max(FakeApi.most, len(FakeApi.asking))
        time.sleep(0.05)  # 同時に流していれば、ほかの質問と重なる長さ
        with FakeApi.lock:
            FakeApi.asking.remove(self.user())
            answer = FakeApi.answers.get(body["question"], {"outcome": "answered", "result": SALES, "conversation_id": "c1"})
            if isinstance(answer, list):
                answer = answer.pop(0)
        if isinstance(answer, int):
            return self.reply(answer, {"code": "ai_unavailable"})
        self.reply(200, answer)


    def do_DELETE(self):
        FakeApi.log.append((self.user(), f"DELETE {self.path}"))
        self.reply(204, {})

    def do_PUT(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        FakeApi.log.append((self.user(), f"PUT {self.path} {body}"))
        self.reply(204, {})


@pytest.fixture
def api(monkeypatch, tmp_path):
    FakeApi.chats, FakeApi.answers, FakeApi.log, FakeApi.asking, FakeApi.most = [], {}, [], [], 0
    server = ThreadingHTTPServer(("127.0.0.1", 0), FakeApi)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    address = f"127.0.0.1:{server.server_port}"
    monkeypatch.setenv("EVAL_API_URL", f"http://{address}")
    monkeypatch.setenv("FIREBASE_AUTH_EMULATOR_HOST", address)
    monkeypatch.setenv("MLFLOW_TRACKING_URI", f"sqlite:///{tmp_path}/mlflow.db")
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く。リポジトリに作らせない
    yield FakeApi
    server.shutdown()


def write_cases(tmp_path, monkeypatch, cases):
    path = tmp_path / "cases.json"
    path.write_text(json.dumps(cases, ensure_ascii=False), encoding="utf-8")
    monkeypatch.setenv("EVAL_CASES", str(path))


def case(number, question, expect, **extra):
    return {"id": f"Q-{number:02d}", "test": "T-25", "question": question, "expect": expect, **extra}


GOOD = [
    case(1, "月別の店舗売上", {"outcome": "answered"}),
    case(2, "データの無い月は", {"outcome": "refused_no_data"}),
    case(3, "続きは", {"outcome": "answered"}, after="最初の質問"),
]


def last_run(tmp_path):
    mlflow.set_tracking_uri(f"sqlite:///{tmp_path}/mlflow.db")
    experiment = mlflow.get_experiment_by_name("storechat-questions")
    assert experiment is not None, "実験 storechat-questions がない"
    runs = mlflow.search_runs([experiment.experiment_id], output_format="list")
    assert len(runs) == 1
    return runs[0]


def test_全部合格なら_終了コード_0_で_実行が残る(api, tmp_path, monkeypatch, capsys):
    api.answers = {"データの無い月は": {"outcome": "refused_no_data", "result": None, "message": "データがありません"}}
    write_cases(tmp_path, monkeypatch, GOOD)
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 0
    out = capsys.readouterr().out
    assert "合格 3/3" in out
    saved = last_run(tmp_path)
    assert saved.data.metrics["matches_expectation/mean"] == 1.0
    assert saved.data.params["cases"] == "cases.json"
    assert saved.data.tags["commit"]


def test_質問は_ケースの数だけ送る_余分に送らない(api, tmp_path, monkeypatch):
    api.answers = {"データの無い月は": {"outcome": "refused_no_data", "result": None}}
    write_cases(tmp_path, monkeypatch, GOOD)
    with pytest.raises(SystemExit):
        run.main()
    questions = [chat["question"] for chat in api.chats]
    assert sorted(questions) == sorted(["月別の店舗売上", "データの無い月は", "最初の質問", "続きは"])


def test_続きの質問は_最初の質問の会話を引き継ぐ(api, tmp_path, monkeypatch):
    api.answers = {"データの無い月は": {"outcome": "refused_no_data", "result": None}}
    write_cases(tmp_path, monkeypatch, GOOD)
    with pytest.raises(SystemExit):
        run.main()
    followup = next(chat for chat in api.chats if chat["question"] == "続きは")
    assert followup["conversation_id"] == "c1"


def test_基準を下回ると_終了コード_1_で_不合格の理由が出る(api, tmp_path, monkeypatch, capsys):
    api.answers = {"月別の店舗売上": {"outcome": "answered", "result": WRONG},
                   "データの無い月は": {"outcome": "refused_no_data", "result": None}}
    write_cases(tmp_path, monkeypatch, GOOD)
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 1
    out = capsys.readouterr().out
    assert "NG Q-01" in out and "数字が、集計 API の結果と違う" in out
    assert "OK Q-02" in out
    assert "合格 2/3" in out
    assert last_run(tmp_path).data.metrics["matches_expectation/mean"] == pytest.approx(2 / 3)


def test_EVAL_ONLY_で_一部の質問だけ_流す(api, tmp_path, monkeypatch):
    api.answers = {"データの無い月は": {"outcome": "refused_no_data", "result": None}}
    write_cases(tmp_path, monkeypatch, GOOD)
    monkeypatch.setenv("EVAL_ONLY", "Q-02")
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 0
    assert [chat["question"] for chat in api.chats] == ["データの無い月は"]


FORGET = ["DELETE /me/preferences", "PUT /me/preferences/compare {'compare': 'none'}"]


def test_1_問ごとに_覚えた設定を消してから聞く(api, tmp_path, monkeypatch):
    """T-621（docs/adr/0077-remembered-answers.md）。"remember" のある問は、消したあとに、別の会話で覚えさせてから聞く。"""
    write_cases(tmp_path, monkeypatch, [
        case(1, "月別の店舗売上", {"outcome": "answered"}),
        case(2, "続きは", {"outcome": "answered"}, after="最初の質問"),
        case(3, "先月の売上は？", {"outcome": "answered"}, remember=["今月の売上は？", "店舗別で"]),
    ])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 0
    blocks = [FORGET + questions for questions in (["月別の店舗売上"], ["最初の質問", "続きは"], ["今月の売上は？", "店舗別で", "先月の売上は？"])]
    assert len(api.log) == sum(map(len, blocks))
    # 2 問ずつ同時に流す（T-662）ので、順番は、その問を聞いた利用者の分だけで見る
    for block in blocks:
        user = next(user for user, entry in api.log if entry == block[-1])
        mine = [entry for owner, entry in api.log if owner == user]
        start = mine.index(block[-1]) - len(block) + 1
        assert mine[start:start + len(block)] == block
    sent = {chat["question"]: chat.get("conversation_id") for chat in api.chats}
    assert sent["今月の売上は？"] is None and sent["店舗別で"] == "c1" and sent["先月の売上は？"] is None


def test_覚えた設定を消せなければ_聞かずに止まる(api, tmp_path, monkeypatch):
    """T-621。前の問で覚えた設定が残ったまま、採点しない。"""
    monkeypatch.setattr(FakeApi, "do_DELETE", lambda self: self.reply(500, {}))
    write_cases(tmp_path, monkeypatch, GOOD[:1])
    with pytest.raises(BaseException):
        run.main()
    assert api.chats == []


def test_質問は_利用者を分けて_2_問ずつ同時に流す(api, tmp_path, monkeypatch):
    """T-662（docs/adr/0054-mlflow-evals.md）。同じ利用者の質問が重ならないことは、偽の API が見ている。"""
    write_cases(tmp_path, monkeypatch, [case(n, f"質問 {n}", {"outcome": "answered"}, after=f"前の質問 {n}") for n in range(1, 9)])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 0
    assert api.most == 2
    assert {user for user, _ in api.log} == {"fake-token", "fake-token google-eval-2@example.com"}
    assert len(api.chats) == 16


def test_調べる答えは_1_人目の利用者で_1_問ずつ流す(api, tmp_path, monkeypatch):
    """T-662。1 問の中で 2 回同時に調べ（ADR-0074）、採用できるのは 1 人目だけ（ADR-0075）なので、同時に流さない。"""
    monkeypatch.setattr(run, "truth_rows", lambda sql: [[1]])
    write_cases(tmp_path, monkeypatch, [case(n, f"調べる {n}", {"outcome": "answered", "kind": "exploration", "truth": "SELECT 1"}) for n in range(1, 4)])
    with pytest.raises(SystemExit):
        run.main()
    assert api.most == 1
    assert {user for user, _ in api.log} == {"fake-token"}
    assert len(api.chats) == 9  # 1 問を 3 回ずつ


RIGHT = {"outcome": "answered", "result": SALES, "conversation_id": "c1"}


def test_EVAL_ROUNDS_で_1_問を何回も流し_全部合ったものだけ合格(api, tmp_path, monkeypatch, capsys):
    """T-717（docs/adr/0084-verified-questions.md）。3 回のうち 1 回でも違えば、その問は不合格。"""
    api.answers = {"たまに外れる": [RIGHT, {**RIGHT, "result": WRONG}, RIGHT]}
    write_cases(tmp_path, monkeypatch, [case(1, "いつも合う", {"outcome": "answered"}), case(2, "たまに外れる", {"outcome": "answered"})])
    monkeypatch.setenv("EVAL_ROUNDS", "3")
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 1
    assert sorted(chat["question"] for chat in api.chats) == ["いつも合う"] * 3 + ["たまに外れる"] * 3
    out = capsys.readouterr().out
    assert "合格 1/2" in out and "3 回とも" in out
    assert out.count("NG Q-02") == 1
    saved = last_run(tmp_path)
    assert saved.data.metrics["pass_rate"] == 0.5
    assert saved.data.params["count"] == "2" and saved.data.params["rounds"] == "3"


def test_EVAL_AI_gemini_は_混雑の_502_を_少し待って聞き直す(api, tmp_path, monkeypatch):
    """T-717。結果は、Claude の記録（docs/eval-results.md に載る）と混ぜない。"""
    waited = []
    monkeypatch.setattr(run, "wait", waited.append)
    monkeypatch.setenv("EVAL_AI", "gemini")
    api.answers = {"混んでいる": [502, 502, RIGHT], "最初の質問": [502, RIGHT]}
    write_cases(tmp_path, monkeypatch, [case(1, "混んでいる", {"outcome": "answered"}), case(2, "続きは", {"outcome": "answered"}, after="最初の質問")])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 0
    assert len(waited) == 3 and min(waited) > 0
    followup = next(chat for chat in api.chats if chat["question"] == "続きは")
    assert followup["conversation_id"] == "c1"
    mlflow.set_tracking_uri(f"sqlite:///{tmp_path}/mlflow.db")
    assert mlflow.get_experiment_by_name("storechat-questions") is None
    assert mlflow.get_experiment_by_name("storechat-questions-gemini") is not None


def test_gemini_でも_混雑が続けば_あきらめて不合格にする(api, tmp_path, monkeypatch, capsys):
    monkeypatch.setattr(run, "wait", lambda seconds: None)
    monkeypatch.setenv("EVAL_AI", "gemini")
    api.answers = {"ずっと混んでいる": [502] * 20}
    write_cases(tmp_path, monkeypatch, [case(1, "ずっと混んでいる", {"outcome": "answered"})])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 1
    assert "HTTP 502" in capsys.readouterr().out
    assert len(api.chats) < 20


def test_Claude_では_502_を聞き直さない(api, tmp_path, monkeypatch):
    """既定は変えない。聞き直すと、費用が増える。"""
    api.answers = {"失敗する": [502, RIGHT]}
    write_cases(tmp_path, monkeypatch, [case(1, "失敗する", {"outcome": "answered"})])
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert stop.value.code == 1
    assert len(api.chats) == 1


@pytest.mark.parametrize("name, value", [("EVAL_AI", "gpt"), ("EVAL_ROUNDS", "0"), ("EVAL_ROUNDS", "three")])
def test_知らない指定なら_聞かずに止まる(api, tmp_path, monkeypatch, name, value):
    write_cases(tmp_path, monkeypatch, GOOD[:1])
    monkeypatch.setenv(name, value)
    with pytest.raises(SystemExit) as stop:
        run.main()
    assert name in str(stop.value.code)
    assert api.chats == []
