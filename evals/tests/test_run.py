"""質問の評価（evals/run.py）を、偽の API で流す（docs/adr/0054-mlflow-evals.md）。

本物の AI は呼ばない。確かめること: 質問を余分に送らない（本物の API では費用になる）・合否が MLflow の実行に残る・終了コードが基準（90%）で決まる。
"""
import json
import threading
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
    answers = {}  # 質問 → チャットの返事
    log = []  # 覚えている設定の変更と、質問を、受け取った順に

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

    def do_GET(self):
        self.reply(200, SALES) if self.path.startswith("/sales") else self.reply(404, {})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path.startswith("/identitytoolkit.googleapis.com/"):
            return self.reply(200, {"idToken": "fake-id-token"})
        if self.path == "/login":
            return self.reply(200, {"token": "fake-token"})
        FakeApi.chats.append(body)
        FakeApi.log.append(body["question"])
        self.reply(200, FakeApi.answers.get(body["question"], {"outcome": "answered", "result": SALES, "conversation_id": "c1"}))


    def do_DELETE(self):
        FakeApi.log.append(f"DELETE {self.path}")
        self.reply(204, {})

    def do_PUT(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        FakeApi.log.append(f"PUT {self.path} {body}")
        self.reply(204, {})


@pytest.fixture
def api(monkeypatch, tmp_path):
    FakeApi.chats, FakeApi.answers, FakeApi.log = [], {}, []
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
    for block in blocks:
        start = api.log.index(block[-1]) - len(block) + 1
        assert api.log[start:start + len(block)] == block
    sent = {chat["question"]: chat.get("conversation_id") for chat in api.chats}
    assert sent["今月の売上は？"] is None and sent["店舗別で"] == "c1" and sent["先月の売上は？"] is None


def test_覚えた設定を消せなければ_聞かずに止まる(api, tmp_path, monkeypatch):
    """T-621。前の問で覚えた設定が残ったまま、採点しない。"""
    monkeypatch.setattr(FakeApi, "do_DELETE", lambda self: self.reply(500, {}))
    write_cases(tmp_path, monkeypatch, GOOD[:1])
    with pytest.raises(BaseException):
        run.main()
    assert api.chats == []
