"""改良サイクルの 1 回の評価（docs/adr/0056-improvement-cycle.md）。評価用の venv（~/venv-forecaster-eval）で流す。

作業コピー（使い捨ての git worktree）の forecaster を、探索用の起点だけで測り、今の最良と比べて、残すか戻すかを決める。
  python evals/cycle/evaluate.py --work /path/to/worktree
確認用の起点は、ここでは測らない（人が採用を決めるときだけ見る）。
今の最良は evals/cycle/best.json。無ければ、いまの作業コピー（main）を同じ手順で測って作る。残すと決めたら、候補の点で書き換える。
終了コード: 0＝残す / 1＝戻す / 2＝評価できない（書き換えさせない物が変わっている・測定に失敗）
"""
import argparse
import ast
import datetime
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "evals"))
from cycle import rules  # noqa: E402

HERE = Path(__file__).resolve().parent
DATA = ROOT / "evals" / "forecast" / "data.npz"
BEST = HERE / "best.json"
LOG = HERE / "log.jsonl"
CANDIDATES = HERE / "candidates"
LINE = re.compile(r"^origin=(\d+) \(.*?\) lgbm\s+(\{.*\})$")


def measure(root, limit=0):
    """root の forecaster（LightGBM）を、探索用の起点で測る。戻りは {起点: RMSSE} と、かかった秒。"""
    cmd = [sys.executable, str(Path(root) / "evals/forecast/compare.py"), "--methods", "lgbm",
           "--origins", ",".join(map(str, rules.SEARCH_ORIGINS)), "--data", str(DATA),
           "--results", str(HERE / ".measure-tmp.json")]
    if limit:
        cmd += ["--limit", str(limit)]
    started = time.time()
    done = subprocess.run(cmd, capture_output=True, text=True, cwd=str(root))
    if done.returncode != 0:
        raise RuntimeError(f"測定に失敗: {done.stderr.strip()[-400:]}")
    scores = {}
    for line in done.stdout.splitlines():
        found = LINE.match(line.strip())
        if found:
            scores[int(found.group(1))] = ast.literal_eval(found.group(2))["rmsse"]
    (HERE / ".measure-tmp.json").unlink(missing_ok=True)
    return scores, time.time() - started


def diff_of(work):
    """作業コピーの HEAD からの変更を、git apply で当て直せる差分（バイト列）で返す。git add していない新しいファイルも入れる。"""
    def git(*args, ok=0):
        done = subprocess.run(["git", "-C", str(work), *args], capture_output=True)
        if done.returncode != ok:
            raise RuntimeError(f"差分を取れない: {done.stderr.decode(errors='replace').strip()[-400:]}")
        return done.stdout

    patch = git("diff", "--binary", "HEAD")
    for name in git("ls-files", "--others", "--exclude-standard", "-z").split(b"\0"):
        if name:
            patch += git("diff", "--binary", "--no-index", "--", "/dev/null", os.fsdecode(name), ok=1)  # 1＝違いがある
    return patch


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--work", required=True, help="使い捨ての作業コピー（git worktree）")
    parser.add_argument("--limit", type=int, default=0, help="動作確認用: 先頭の系列だけ（記録しない）")
    args = parser.parse_args()
    work = Path(args.work).resolve()

    changed = rules.protected_changed(ROOT, work)
    if changed:
        print(f"評価できない: 書き換えさせない物が変わっている: {changed}")
        return 2

    try:
        patch = diff_of(work)
    except RuntimeError as error:
        print(f"評価できない: {error}")
        return 2

    seconds = 0.0
    if BEST.exists() and not args.limit:
        best = {int(k): v for k, v in json.loads(BEST.read_text())["scores"].items()}
    else:
        best, took = measure(ROOT, args.limit)
        seconds += took
        print(f"今の最良（main）: {best}")
        if not args.limit:
            BEST.write_text(json.dumps({"scores": best, "source": "main"}, indent=1))

    try:
        candidate, took = measure(work, args.limit)
    except RuntimeError as error:
        print(f"評価できない: {error}")
        return 2
    seconds += took
    decision = rules.decide(candidate, best)
    print(f"候補: {candidate}\n最良: {best}\n決め: {'残す' if decision.keep else '戻す'}（{decision.reason}）")

    if not args.limit:
        stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
        patch_path = ""
        if decision.keep:
            CANDIDATES.mkdir(exist_ok=True)
            patch_path = str(CANDIDATES / f"{stamp}.patch")
            Path(patch_path).write_bytes(patch)
            BEST.write_text(json.dumps({"scores": candidate, "source": patch_path}, indent=1))
        with LOG.open("a") as log:
            log.write(json.dumps({"time": stamp, "keep": decision.keep, "reason": decision.reason, "candidate": candidate,
                                  "best": best, "seconds": round(seconds, 1), "patch": patch_path}, ensure_ascii=False) + "\n")
    return 0 if decision.keep else 1


if __name__ == "__main__":
    sys.exit(main())
