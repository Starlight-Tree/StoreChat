"""改良サイクルの規則（docs/adr/0056-improvement-cycle.md）。

採否の規則・探索用と確認用の分け方・書き換えさせない物の検査・実行の上限。
サイクルが自分で緩められてはいけない決まりなので、このファイル自身も書き換えさせない物に入れる。
"""
import hashlib
from dataclasses import dataclass
from pathlib import Path

# 起点（隠す 28 日の始まり）の分け方。evals/forecast/compare.py の ORIGINS を半分ずつに分けた初期案。
SEARCH_ORIGINS = (731, 912, 1040)  # サイクルが採否に使う
CONFIRM_ORIGINS = (821, 1004, 1068)  # 人が採用を決めるときだけ見る

MIN_GAIN = 0.005  # 平均の RMSSE の改善の、最小の幅。最初の 1 周で測ってから見直す

# サイクルが編集できない物。採点の定義・合格基準・この規則。
PROTECTED_FILES = (
    "evals/forecast/compare.py",
    "forecaster/metrics.py",
    "evals/judging.py",
    "evals/cases.json",
    "evals/followups.json",
    "evals/cycle/rules.py",
)


@dataclass(frozen=True)
class Decision:
    keep: bool
    reason: str


def decide(candidate, best, min_gain=MIN_GAIN):
    """候補を残すか。candidate と best は、探索用の起点ごとの RMSSE（小さいほど良い）。

    残す条件は 2 つとも満たすこと: 探索用の起点の過半で今の最良より良い・平均の改善が min_gain 以上。
    確認用の起点が混ざっていたら、採否に使わせない（ValueError）。
    """
    if set(candidate) & set(CONFIRM_ORIGINS) or set(best) & set(CONFIRM_ORIGINS):
        raise ValueError("確認用の起点は、採否に使わない（人が採用を決めるときだけ見る）")
    if set(candidate) != set(SEARCH_ORIGINS) or set(best) != set(SEARCH_ORIGINS):
        raise ValueError(f"探索用の起点 {list(SEARCH_ORIGINS)} がそろっていない")
    wins = sum(candidate[o] < best[o] for o in SEARCH_ORIGINS)
    gain = sum(best[o] - candidate[o] for o in SEARCH_ORIGINS) / len(SEARCH_ORIGINS)
    if wins * 2 <= len(SEARCH_ORIGINS):
        return Decision(False, f"良い起点が過半でない（{wins}/{len(SEARCH_ORIGINS)}）")
    if round(gain, 9) < min_gain:
        return Decision(False, f"平均の改善が基準 {min_gain} に届かない（{gain:.4f}）")
    return Decision(True, f"過半の起点（{wins}/{len(SEARCH_ORIGINS)}）で良く、平均が {gain:.4f} 良い（基準 {min_gain}）")


def _digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest() if path.is_file() else None


def protected_changed(main_root, work_root, files=PROTECTED_FILES):
    """作業コピーで、書き換えさせない物が変わっている（消えた・足された）ものの一覧。"""
    main_root, work_root = Path(main_root), Path(work_root)
    return [name for name in files if _digest(main_root / name) != _digest(work_root / name)]


class Budget:
    """1 回の実行の上限。実験の数・時間（秒）・費用（円）のどれかに達したら止まる。"""

    def __init__(self, max_experiments, max_seconds, max_cost):
        self.max_experiments, self.max_seconds, self.max_cost = max_experiments, max_seconds, max_cost
        self.experiments, self.seconds, self.cost = 0, 0.0, 0.0

    def record(self, seconds, cost):
        self.experiments += 1
        self.seconds += seconds
        self.cost += cost

    def stop_reason(self):
        if self.experiments >= self.max_experiments:
            return f"実験の数が上限（{self.max_experiments}）に達した"
        if self.seconds >= self.max_seconds:
            return f"時間が上限（{self.max_seconds} 秒）に達した"
        if self.cost >= self.max_cost:
            return f"費用が上限（{self.max_cost} 円）に達した"
        return None

    def allow(self):
        return self.stop_reason() is None
