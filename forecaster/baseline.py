"""比べる基準の予測（docs/adr/0012-forecasting.md）。"""
import numpy as np

WEEK = 7


def seasonal_naive(history, horizon):
    """季節ナイーブ: 先の日の値は、直前の 1 週間の同じ曜日の値。

    history は、最後の軸が日付順の販売数（1 つの系列でも、系列×日の表でもよい）。horizon 日分を返す。
    """
    history = np.asarray(history)
    if history.shape[-1] < WEEK:
        raise ValueError("1 週間より短いデータからは、予測できません")
    last_week = history[..., -WEEK:]
    return last_week[..., np.arange(horizon) % WEEK]
