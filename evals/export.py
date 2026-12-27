#!/usr/bin/env python3
"""MLflow の記録を、Git に入れる文書 docs/eval-results.md に書き出す（docs/adr/0054-mlflow-evals.md）。

MLflow の記録は、サーバーの SQLite ファイルにあって、Git の外にある。数字を文書として残し、差分を見られるようにするためのもの。
並びは、結論のまとめ → 結果 → 言葉の意味・限界・記録の元（Hugging Face のモデルカードの評価の欄と同じ順）。
予測は、7 日前の値（基準）と比べて誤差が何割小さいかでも示す（fev-bench の skill score と同じ考え方）。
使い方: python evals/export.py   （scripts/evals.sh と evals/conversations/run.sh の終わりで流れる）
"""
import math
import sys
import time
from pathlib import Path

import mlflow

from common import tracking_uri

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT / "docs" / "eval-results.md"
LATEST = 10  # 質問の評価と会話の探索は、新しい順にこの数だけ載せる
NONE = "まだ記録がありません。"
BASELINE = "naive7"

# データの呼び名（log_results.py の --dataset）と、載せる順。先頭が今のデータ（アプリの予測が学ぶデータ）
# 値は（今か前か, 長さ, 中身）
DATASETS = {
    "3y-seed62": ("今のデータ", "3 年分", "2023-12〜2026-11。飲料が気温に反応する。ADR-0062"),
    "3y-seed58": ("前のデータ", "3 年分", "旬のずれと店の揺れまで。ADR-0058"),
    "3y": ("前のデータ", "3 年分", "作り直す前"),
    "7y": ("前のデータ", "7 年分・評価専用", "作り直す前"),
}
CURRENT, CURRENT_NAME = "lgbm", "今の予測（LightGBM）"  # アプリが今使う予測
METHODS = {
    "lgbm": "LightGBM（今の予測）",
    "lgbm_year": "LightGBM＋1 年前の値",
    "lgbm_wx": "LightGBM＋気温（評価用の予報）",
    "lgbm_normal": "LightGBM＋平年の気温",
    "chronos2": "Chronos-2（基盤モデル）",
    "chronos3base": "Chronos-3 base（基盤モデル）",
    "timesfm3": "TimesFM 3.0（基盤モデル）",
    "ets": "ETS（指数平滑・週の周期）",
    "mstl": "MSTL（週と年の周期に分ける）",
    "arima": "SARIMA（週の周期）",
    "naive364": "1 年前の同じ曜日の値",
    "naive7": "7 日前の値（基準）",
}
# 会話の探索の項目（evals/conversations/rubric.md の見出し）
ITEMS = {"intent": "意図に合う", "followup": "続きが通じる", "recovery": "次の手が分かる", "tone": "言い方が自然"}

GLOSSARY = [
    "- **RMSSE**: 商品ごとの誤差を、「前の日の値をそのまま使ったときの誤差」で割った数。200 商品の平均。小さいほど当たる",
    "- **WAPE**: 外れた数の合計を、売れた数の合計で割った割合",
    "- **偏り**: 予測の合計が、売れた数の合計より何 % 多いか（マイナスは少なく見積もった）",
    "- **起点**: 隠して当てる 28 日の始まり。起点ごとに、その前の日までで学び、続く 28 日を当てる",
    "- **7 日前の値より誤差が小さい**: 起点ごとの RMSSE の比（方法 ÷ 7 日前の値）の幾何平均を 1 から引いた割合。"
    "0% が基準と同じ、大きいほど良い",
    "- **勝った起点**: 7 日前の値より RMSSE が小さかった起点の数 / 比べた起点の数",
]
LIMITS = [
    "- データは架空（合成データ。[ADR-0006](adr/0006-synthetic-data.md)・[ADR-0058](adr/0058-realistic-seed.md)）。実際の店の売上ではない",
    "- 予測は 28 日先まで。商品ごと（全店舗の合計）に測る",
    "- 起点の数が違う方法どうしの平均は、条件が違うので、そのままは比べられない（別の表に分けた）",
    "- 質問の評価は、決まった質問の集合での結果。会話の探索は、合否の基準にしない（[ADR-0039](adr/0039-conversation-exploration.md)）",
    "- 「秒」は、測った機械（手元・GitHub Actions）で変わる。同じ表の中だけで比べる",
]
GUIDE = "列の言葉（RMSSE・WAPE・偏り・起点）は、下の「言葉の意味」。"


def title(name):
    """見出しの名前。例: 今のデータ（3 年分。2023-12〜2026-11。飲料が気温に反応する。ADR-0062）"""
    if name not in DATASETS:
        return name
    kind, span, note = DATASETS[name]
    return f"{kind}（{span}。{note}）"


def short(name):
    """まとめの名前。例: 今のデータ。3 年分"""
    if name not in DATASETS:
        return name
    kind, span, _ = DATASETS[name]
    return f"{kind}。{span}"


def runs_of(name):
    experiment = mlflow.get_experiment_by_name(name)
    if experiment is None:
        return []
    return mlflow.search_runs([experiment.experiment_id], order_by=["attributes.start_time DESC"], output_format="list")


def when(run):
    return time.strftime("%Y-%m-%d %H:%M", time.localtime(run.info.start_time / 1000))


def started(run):
    """会話の探索の開始（タグ 20261214-183747）を、2026-12-14 18:37 にする。"""
    value = run.data.tags.get("started", "")
    if len(value) == 15 and value[8] == "-":
        return f"{value[:4]}-{value[4:6]}-{value[6:8]} {value[9:11]}:{value[11:13]}"
    return when(run)


def origins(run):
    return [o for o in run.data.tags.get("origins", "").split(",") if o]


def per_origin(run):
    return {o: run.data.metrics[f"rmsse/o{o}"] for o in origins(run) if f"rmsse/o{o}" in run.data.metrics}


def versus_baseline(run, baseline):
    """7 日前の値と比べた、誤差の小ささ（割合）と、勝った起点の数・比べた起点の数。比べられなければ None。"""
    if baseline is None:
        return None
    mine, base = per_origin(run), per_origin(baseline)
    common = [o for o in mine if o in base and base[o] > 0]
    if not common:
        return None
    ratio = math.exp(sum(math.log(mine[o] / base[o]) for o in common) / len(common))
    return 1 - ratio, sum(mine[o] < base[o] for o in common), len(common)


def forecast_row(run, baseline):
    m, method = run.data.metrics, run.data.params["method"]
    if method == BASELINE:
        skill, wins = "0%（基準）", "－"
    else:
        compared = versus_baseline(run, baseline)
        skill, wins = ("－", "－") if compared is None else (f"{compared[0] * 100:.1f}%", f"{compared[1]}/{compared[2]}")
    return (f"| {METHODS.get(method, method)} | {skill} | {wins} | {m['rmsse_mean']:.3f} | {m['wape_mean'] * 100:.1f}% | "
            f"{m['bias_mean'] * 100:+.1f}% | {m['seconds_mean']:.0f} | {method} |")


def forecast_table(runs, baseline):
    header = ["| 方法 | 7 日前の値より誤差が小さい | 勝った起点 | RMSSE | WAPE | 偏り | 秒（1 起点あたり） | 記録の名前 |",
              "|---|---|---|---|---|---|---|---|"]
    return header + [forecast_row(run, baseline) for run in sorted(runs, key=lambda item: item.data.metrics["rmsse_mean"])]


def by_dataset():
    datasets = {}
    for run in runs_of("storechat-forecast"):
        datasets.setdefault(run.data.params["dataset"], []).append(run)
    order = [name for name in DATASETS if name in datasets] + sorted(name for name in datasets if name not in DATASETS)
    return [(name, datasets[name]) for name in order]


def split(runs):
    """起点がいちばん多い方法（本の表）と、それより少ない方法（別の表）に分ける。"""
    most = max(len(origins(run)) for run in runs)
    return [run for run in runs if len(origins(run)) == most], [run for run in runs if len(origins(run)) < most], most


def forecast_section(datasets):
    if not datasets:
        return [NONE]
    lines = [GUIDE, ""]
    for name, runs in datasets:
        main, fewer, most = split(runs)
        baseline = next((run for run in runs if run.data.params["method"] == BASELINE), None)
        lines += [f"### {title(name)}", "", f"起点 {most} つの平均。", "", *forecast_table(main, baseline), ""]
        if fewer:
            lines += ["起点の数が違う方法（自分の起点だけで、7 日前の値と比べた）:", "", *forecast_table(fewer, baseline), ""]
    return lines


def skill(run, baseline):
    """7 日前の値より誤差が何 % 小さいか（文字）。比べられなければ None。"""
    compared = versus_baseline(run, baseline) if run is not baseline else None
    return None if compared is None else f"{compared[0] * 100:.1f}%"


def forecast_summary(datasets):
    """今のデータ（先頭）だけをまとめる。前のデータは、比較の節の見出しの下だけに載せる。"""
    if not datasets:
        return []
    name, runs = datasets[0]
    main, _, most = split(runs)
    baseline = next((run for run in runs if run.data.params["method"] == BASELINE), None)
    best = min(main, key=lambda item: item.data.metrics["rmsse_mean"])
    current = next((run for run in main if run.data.params["method"] == CURRENT), None)
    text = f"- 予測（{short(name)}・起点 {most} つ）: "
    if current is not None and current is not best and skill(current, baseline) and skill(best, baseline):
        text += (f"{CURRENT_NAME}は、7 日前の値より誤差が {skill(current, baseline)} 小さい。"
                 f"いちばん当たるのは {METHODS.get(best.data.params['method'], best.data.params['method'])}の {skill(best, baseline)}。")
    else:
        text += f"いちばん当たるのは {METHODS.get(best.data.params['method'], best.data.params['method'])}。"
        if skill(best, baseline):
            text += f"7 日前の値より誤差が {skill(best, baseline)} 小さい。"
    return [text]


def question_section(runs):
    if not runs:
        return [NONE]
    lines = ["AI が、決まった質問の集合を、正しい集計に読み替えたかを採点する。合格率が基準を下回ると不合格。"
             "調べる答え（explorations.json）は 1 問を 3 回ずつ流し、誤答が 1 つでもあれば不合格（[ADR-0074](adr/0074-explore-twice.md)）。", "",
             "| 日時 | コミット | 質問の集合 | 件数 | 合格率 | 基準 | いちばん遅い回答（秒） |", "|---|---|---|---|---|---|---|"]
    for run in runs:
        m, p = run.data.metrics, run.data.params
        slowest = m.get("answer_seconds/max")
        wrong = f"（誤答 {m['wrong_answers']:.0f}）" if m.get("wrong_answers") else ""
        lines.append(f"| {when(run)} | {run.data.tags.get('commit', '')} | {p.get('cases', '')} | {p.get('count', '')} | "
                     f"{m.get('pass_rate', 0):.0%}{wrong} | {float(p.get('threshold', 0)):.0%} | {'' if slowest is None else f'{slowest:.1f}'} |")
    return lines


def question_summary(runs):
    if not runs:
        return []
    m, p = runs[0].data.metrics, runs[0].data.params
    rate = m.get("pass_rate", 0)
    result = "すべて合格" if rate >= 1 else f"のうち {rate:.0%} が合格"
    return [f"- 質問の評価（{when(runs[0])}）: {p.get('count', '')} 問{result}（基準 {float(p.get('threshold', 0)):.0%}）。"]


def conversation_section(runs):
    if not runs:
        return [NONE]
    keys = sorted({key.split("/", 1)[1] for run in runs for key in run.data.metrics if key.startswith("pass/")})
    keys = [key for key in ITEMS if key in keys] + [key for key in keys if key not in ITEMS]
    lines = ["AI が演じる利用者がアプリと話し、別の AI が項目ごとに判定する。結果は、合否の基準にしない（ADR-0039）。", "",
             "| 開始 | コミット | 会話の数 | " + " | ".join(ITEMS.get(key, key) for key in keys) + " | Claude の費用（円） |",
             "|---|---|---|" + "---|" * len(keys) + "---|"]
    for run in runs:
        m = run.data.metrics
        cells = [f"合格 {m.get(f'pass/{key}', 0):.0f}・不合格 {m.get(f'fail/{key}', 0):.0f}・不明 {m.get(f'unknown/{key}', 0):.0f}"
                 for key in keys]
        lines.append(f"| {started(run)} | {run.data.tags.get('commit', '')} | {m.get('conversations', 0):.0f} | "
                     + " | ".join(cells) + f" | {m.get('claude_yen', 0):.0f} |")
    return lines


def conversation_summary(runs):
    if not runs:
        return []
    return [f"- 会話の探索（{started(runs[0])}）: {runs[0].data.metrics.get('conversations', 0):.0f} 会話。合否の基準にはしない。"]


def build(uri):
    mlflow.set_tracking_uri(uri)
    datasets = by_dataset()
    questions = runs_of("storechat-questions")[:LATEST]
    conversations = runs_of("storechat-conversations")[:LATEST]
    summary = forecast_summary(datasets) + question_summary(questions) + conversation_summary(conversations)
    lines = ["# 評価の結果", "",
             "## まとめ", "", *(summary or ["（記録なし）"]), "",
             "## 予測の方法の比較", "", *forecast_section(datasets), "",
             "## 質問の評価", "", *question_section(questions), "",
             "## 会話の探索", "", *conversation_section(conversations), "",
             "## 言葉の意味", "", *GLOSSARY, "",
             "## 限界", "", *LIMITS, "",
             "## 記録の元", "",
             "このファイルは evals/export.py が MLflow から書き出す。手で直さない（[ADR-0054](adr/0054-mlflow-evals.md)）。",
             "記録の元は MLflow（開発用サーバー）。画面は `scripts/mlflow.sh start` のあと http://localhost:5100（予測は「Model training」の"
             "実験 `storechat-forecast`）。", ""]
    return "\n".join(lines)


def main():
    OUTPUT.write_text(build(tracking_uri()), encoding="utf-8")
    print(f"書き出しました: {OUTPUT.relative_to(ROOT)}")


if __name__ == "__main__":
    sys.exit(main())
