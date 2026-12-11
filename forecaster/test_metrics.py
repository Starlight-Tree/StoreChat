"""T-70: RMSSE が、既知の値と合う（定義は docs/adr/0012-forecasting.md）。"""
import math

import pytest

from metrics import rmsse


def test_rmsse_matches_a_hand_calculation():
    # 最初に売れた日より後の学習データは 2, 4, 4, 6。前の日との差の 2 乗の平均は (4 + 0 + 4) / 3
    train = [0, 0, 2, 4, 4, 6]
    # 予測の誤差の 2 乗の平均は (4 + 0) / 2 = 2
    assert rmsse(train, actual=[6, 8], forecast=[4, 8]) == pytest.approx(math.sqrt(2 / (8 / 3)))


def test_a_perfect_forecast_scores_zero():
    assert rmsse([1, 3, 2], actual=[5, 1], forecast=[5, 1]) == 0


# 売れた日がない、1 日だけ、ずっと同じ数、データがない
@pytest.mark.parametrize("train", [[0, 0, 0], [0, 0, 5], [4, 4, 4], []])
def test_rmsse_is_empty_when_the_scale_cannot_be_computed(train):
    assert rmsse(train, actual=[1], forecast=[2]) is None
