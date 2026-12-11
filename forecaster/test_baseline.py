"""T-71: ベースライン（7 日前の値）の予測が、既知の値と合う。"""
import numpy as np
import pytest

from baseline import seasonal_naive


def test_each_day_repeats_the_same_weekday_of_the_last_week():
    history = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10]
    # 直前の 1 週間は 4〜10。8 日目からは、同じ週をもう一度くり返す
    assert seasonal_naive(history, 9).tolist() == [4, 5, 6, 7, 8, 9, 10, 4, 5]


def test_many_series_are_forecast_at_once():
    history = np.array([[1, 2, 3, 4, 5, 6, 7], [10, 20, 30, 40, 50, 60, 70]])
    assert seasonal_naive(history, 2).tolist() == [[1, 2], [10, 20]]


def test_less_than_a_week_of_history_is_rejected():
    with pytest.raises(ValueError):
        seasonal_naive([1, 2, 3, 4, 5, 6], 1)
