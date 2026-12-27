"""MLflow の記録を、Git に入れる文書に書き出す（evals/export.py。docs/adr/0054-mlflow-evals.md）。"""
import sys
from pathlib import Path

import mlflow
import pytest

import export
from forecast import log_results

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "conversations"))
import simulate  # noqa: E402


def one(rmsse, wape=0.3, bias=-0.01, seconds=1.0):
    return {"rmsse": rmsse, "wape": wape, "bias": bias, "seconds": seconds}


@pytest.fixture
def store(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)  # SQLite の記録は、成果物を ./mlruns に置く
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    mlflow.set_tracking_uri(uri)

    forecast = {"lgbm": {"731": one(0.8, seconds=30.0), "1068": one(0.6, wape=0.31, seconds=50.0)},
                "naive7": {"731": one(1.0, seconds=0.0), "1068": one(1.0, seconds=0.0)},
                "chronos2": {"1068": one(0.82, wape=0.32, bias=-0.022, seconds=128.0)}}
    log_results.log_results(forecast, dataset="3y", context=1024, data_sha="abc", commit="deadbee", source="results.json")

    mlflow.set_experiment("storechat-questions")
    with mlflow.start_run(run_name="cases.json@abc1234"):
        mlflow.set_tags({"commit": "abc1234", "kind": "questions"})
        mlflow.log_params({"cases": "cases.json", "count": 39, "threshold": 0.9})
        mlflow.log_metrics({"pass_rate": 0.95, "answer_seconds/max": 8.4})

    mlflow.set_experiment("storechat-conversations")
    run = {"started": "20261214-183747", "commit": "8284f07", "items": ["intent", "tone"], "claude_yen": 12.0,
           "conversations": [{"id": "S01", "turns": [], "verdicts": {
               "intent": {"verdict": "pass", "turn": 1, "reason": ""}, "tone": {"verdict": "fail", "turn": 2, "reason": "そっけない"}}}]}
    with mlflow.start_run(run_name=run["started"]):
        mlflow.set_tags({"kind": "conversations", "commit": run["commit"], "started": run["started"]})
        simulate.save(run)
    return uri


def test_書き出した文書は_手で直さないと書いてある(store):
    assert "evals/export.py が MLflow から書き出す" in export.build(store)


def row(text, label):
    return next(line for line in text.splitlines() if line.startswith(f"| {label} |"))


def test_最初に_結論のまとめがある(store):
    text = export.build(store)
    assert text.index("## まとめ") < text.index("## 予測の方法の比較")
    summary = text[text.index("## まとめ"):text.index("## 予測の方法の比較")]
    assert "いちばん当たるのは LightGBM（今の予測）" in summary
    assert "7 日前の値より誤差が 30.7% 小さい" in summary  # 起点ごとの比 0.8・0.6 の幾何平均 0.693
    assert "39 問" in summary and "95%" in summary


def test_予測は_データと方法を日本語の名前で出す(store):
    text = export.build(store)
    assert "### 前のデータ（3 年分。作り直す前）" in text
    assert "### 3y" not in text
    assert row(text, "LightGBM（今の予測）").endswith("| lgbm |")  # 記録の名前も残す


def test_予測は_7日前の値と比べた割合と_勝った起点の数を出す(store):
    text = export.build(store)
    assert row(text, "LightGBM（今の予測）").startswith("| LightGBM（今の予測） | 30.7% | 2/2 | 0.700 | 30.5% | -1.0% | 40 |")
    assert row(text, "7 日前の値（基準）").startswith("| 7 日前の値（基準） | 0%（基準） | － | 1.000 |")


def test_起点の数が違う方法は_別の表に分ける(store):
    text = export.build(store)
    lines = text.splitlines()
    note = next(i for i, line in enumerate(lines) if "起点の数が違う" in line)
    chronos = lines.index(row(text, "Chronos-2（基盤モデル）"))
    assert lgbm_before(lines, note) and chronos > note
    assert row(text, "Chronos-2（基盤モデル）").startswith("| Chronos-2（基盤モデル） | 18.0% | 1/1 | 0.820 |")


def lgbm_before(lines, index):
    return any(line.startswith("| LightGBM（今の予測） |") for line in lines[:index])


def test_言葉の意味と限界と記録の元を_最後に書く(store):
    text = export.build(store)
    assert text.index("## 言葉の意味") > text.index("## 会話の探索")
    for word in ("RMSSE", "WAPE", "偏り", "起点"):
        assert f"**{word}**" in text
    assert "## 限界" in text and "架空" in text
    assert text.index("## 記録の元") > text.index("## 限界")


def test_質問の評価は_コミットと合格率が出る(store):
    text = export.build(store)
    assert "## 質問の評価" in text
    assert "abc1234" in text and "95%" in text and "cases.json" in text


def test_会話の探索は_項目を日本語の名前で_合格数を言葉で出す(store):
    text = export.build(store)
    assert "## 会話の探索" in text
    assert "| 意図に合う |" in text and "| 言い方が自然 |" in text
    line = next(line for line in text.splitlines() if "8284f07" in line)
    assert line.startswith("| 2026-12-14 18:37 |")
    assert "合格 1・不合格 0・不明 0" in line  # intent
    assert "合格 0・不合格 1・不明 0" in line  # tone


def summary_of(text):
    return text[text.index("## まとめ"):text.index("## 予測の方法の比較")]


def test_調べる答えの誤答は_合格率の横に出る(store):
    """T-589（docs/adr/0074-explore-twice.md）。合格率が基準より高くても、誤答があれば不合格なので、見えるようにする"""
    mlflow.set_experiment("storechat-questions")
    for wrong in (0, 1):
        with mlflow.start_run():
            mlflow.log_params({"cases": f"explorations-{wrong}.json", "count": 10, "threshold": 0.9})
            mlflow.log_metrics({"pass_rate": 0.97, "wrong_answers": wrong})
    rows = {name: line for line in export.question_section(export.runs_of("storechat-questions"))
            for name in ("explorations-0", "explorations-1") if name in line}
    assert "| 97%（誤答 1） |" in rows["explorations-1"]
    assert "| 97% |" in rows["explorations-0"]


def test_まとめの質問は_節と同じ呼び名で_合格率を出す(store):
    summary = summary_of(export.build(store))
    assert "- 質問の評価（" in summary and "39 問のうち 95% が合格（基準 90%）" in summary
    assert "質問の読み取り" not in summary


def test_まとめの質問は_全問合格なら_すべて合格と書く(store):
    mlflow.set_experiment("storechat-questions")
    with mlflow.start_run(run_name="cases.json@abc5678"):
        mlflow.log_params({"cases": "cases.json", "count": 39, "threshold": 0.9})
        mlflow.log_metrics({"pass_rate": 1.0})
    assert "39 問すべて合格（基準 90%）" in summary_of(export.build(store))


def test_予測の表の前に_列の言葉の案内がある(store):
    text = export.build(store)
    guide = text.index("列の言葉（RMSSE・WAPE・偏り・起点）は、下の「言葉の意味」。")
    assert text.index("## 予測の方法の比較") < guide < text.index("| 方法 |")


def test_限界に_秒は測った機械で変わると書く(store):
    text = export.build(store)
    limits = text[text.index("## 限界"):text.index("## 記録の元")]
    assert "- 「秒」は、測った機械（手元・GitHub Actions）で変わる。同じ表の中だけで比べる" in limits


@pytest.fixture
def two_data(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    uri = f"sqlite:///{tmp_path}/mlflow.db"
    mlflow.set_tracking_uri(uri)
    old = {"lgbm": {"731": one(0.7)}, "naive7": {"731": one(1.0)}}
    log_results.log_results(old, dataset="3y", context=1024, data_sha="abc", commit="deadbee", source="results.json")
    new = {"lgbm": {"731": one(0.8), "1068": one(0.8)}, "lgbm_wx": {"731": one(0.7), "1068": one(0.8)},
           "naive7": {"731": one(1.0), "1068": one(1.0)}}
    log_results.log_results(new, dataset="3y-seed62", context=1024, data_sha="def", commit="deadbee", source="results.json")
    return uri


def test_まとめの予測は_今のデータの今の予測を先に出す(two_data):
    summary = summary_of(export.build(two_data))
    assert ("- 予測（今のデータ。3 年分・起点 2 つ）: 今の予測（LightGBM）は、7 日前の値より誤差が 20.0% 小さい。"
            "いちばん当たるのは LightGBM＋気温（評価用の予報）の 25.2%。") in summary  # 0.7・0.8 の幾何平均 0.748
    assert summary.count("- 予測") == 1  # 前のデータは、比較の節の見出しの下だけ


def test_データの見出しは_今のデータと前のデータに分ける(two_data):
    text = export.build(two_data)
    assert text.index("### 今のデータ（3 年分。") < text.index("### 前のデータ（3 年分。作り直す前）")
    shown = [line for line in text.splitlines() if line.startswith(("###", "- 予測"))]  # リンク先のファイル名は見ない
    assert shown and not any("seed" in line for line in shown)


def test_記録が無い実験は_無いと書く(tmp_path, monkeypatch):
    monkeypatch.chdir(tmp_path)
    uri = f"sqlite:///{tmp_path}/empty.db"
    text = export.build(uri)
    assert text.count("まだ記録がありません") == 3
