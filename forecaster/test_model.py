"""予測の入力に、予測する日には分からないはずの数が混ざらないことと、予測の形を確かめる。"""
import datetime

import numpy as np

from model import HORIZON, Series, features, forecast


def sample_series(days=200, count=4):
    """曜日で売れ方が変わる、小さなデータ。"""
    dates = [datetime.date(2026, 1, 1) + datetime.timedelta(days=i) for i in range(days + HORIZON)]
    units = np.array([[3 + series + (dates[day].weekday() >= 5) * 4 for day in range(days)] for series in range(count)])
    ids = np.arange(1, count + 1)
    return Series(units=units, store_ids=ids, product_ids=ids + 100, category_ids=np.ones(count, dtype=int),
                  dates=dates, holidays=np.zeros(len(dates), dtype=bool))


def test_features_never_use_sales_newer_than_28_days_before_the_day():
    series = sample_series()
    target = 150
    before = features(series, np.array([target]))
    # 予測する日の 27 日前より新しい販売数を、全部変える
    series.units[:, target - 27:] = 999
    assert np.array_equal(features(series, np.array([target])), before)


def test_the_day_28_days_before_is_used():
    series = sample_series()
    before = features(series, np.array([150]))
    series.units[:, 150 - 28] = 999
    assert not np.array_equal(features(series, np.array([150])), before)


def test_forecast_returns_28_days_per_series_without_negative_numbers():
    series = sample_series()
    predicted = forecast(series, rounds=20)
    assert predicted.shape == (4, HORIZON)
    assert (predicted >= 0).all()


def test_the_same_data_gives_the_same_forecast():
    assert np.array_equal(forecast(sample_series(), rounds=20), forecast(sample_series(), rounds=20))
