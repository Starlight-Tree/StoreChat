"""evals の共通部分（docs/adr/0054-mlflow-evals.md）: API の呼び出し・ログイン・MLflow の接続先と、実行の探し方。"""
import json
import os
import subprocess
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

import mlflow

HERE = Path(__file__).resolve().parent
# 開発用の MLflow サーバー（scripts/mlflow.sh）。環境変数 MLFLOW_TRACKING_URI で替えられる（試験は SQLite のファイルにする）
DEFAULT_TRACKING_URI = "http://127.0.0.1:5100"
# 手元（Auth エミュレーター）の「Google でログイン」と同じ、偽の Google アカウントの名前
# （frontend/app/login/login-form.tsx の LOCAL_GOOGLE_ACCOUNT と同じ人。ADR-0029）
LOCAL_GOOGLE_NAME = "google-local"


def tracking_uri():
    return os.environ.get("MLFLOW_TRACKING_URI", DEFAULT_TRACKING_URI)


def find_run(experiment_id, name):
    """実験の中から、名前が name の実行を探し、その ID を返す。なければ None。"""
    found = mlflow.search_runs([experiment_id], filter_string=f"tags.mlflow.runName = '{name}'", output_format="list")
    return found[0].info.run_id if found else None


def git_commit():
    done = subprocess.run(["git", "rev-parse", "--short", "HEAD"], cwd=HERE, capture_output=True, text=True)
    return done.stdout.strip() or "不明"


def call(url, body=None, token=None, method=None):
    """API を呼び、(状態コード, 本文) を返す。method を省くと、本文があれば POST、なければ GET。本文のない返事（204）は {}。"""
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=90) as response:
            return response.status, {} if response.status == 204 else json.load(response)
    except urllib.error.HTTPError as error:
        try:
            return error.code, json.load(error)
        except json.JSONDecodeError:
            return error.code, {}


def mint_id_token(name):
    """Auth エミュレーターに、偽の Google アカウント（name@example.com）でログインし、ID トークンを返す。エミュレーターは、署名のない ID トークンを受け付ける。"""
    host = os.environ["FIREBASE_AUTH_EMULATOR_HOST"]
    account = json.dumps({"sub": name, "email": f"{name}@example.com", "email_verified": True})
    status, body = call(
        f"http://{host}/identitytoolkit.googleapis.com/v1/accounts:signInWithIdp?key=any",
        {
            "postBody": f"id_token={urllib.parse.quote(account)}&providerId=google.com",
            "requestUri": "http://localhost",
            "returnSecureToken": True,
            "returnIdpCredential": True,
        },
    )
    if status != 200:
        sys.exit(f"エミュレーターにログインできません: HTTP {status}")
    return body["idToken"]


def login(base, name=LOCAL_GOOGLE_NAME):
    """API に、偽の Google アカウント name でログインし、トークンを返す。初めての人は、API が作る（docs/adr/0030-open-google-login.md）。"""
    status, body = call(f"{base}/login", {"id_token": mint_id_token(name)})
    if status != 200:
        sys.exit(f"ログインできません: HTTP {status}")
    return body["token"]


def forget_preferences(base, token):
    """覚えている設定（聞き返しへの答えと比べ方）を消す。前の質問で覚えたことが、次の質問に効かないように（docs/adr/0077-remembered-answers.md）。"""
    for path, body, method in (("/me/preferences", None, "DELETE"), ("/me/preferences/compare", {"compare": "none"}, "PUT")):
        status, _ = call(f"{base}{path}", body, token, method)
        if status != 204:
            raise RuntimeError(f"覚えている設定を消せません: {method} {path} HTTP {status}")
