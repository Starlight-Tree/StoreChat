"""予測の入力に、予測する日には分からないはずの数が混ざらないことと、予測の形を確かめる。"""
import datetime

import numpy as np

from model import HORIZON, Series, features, forecast, upper


def sample_series(days=200, count=4):
    """曜日で売れ方が変わる、小さなデータ。"""
    dates = [datetime.date(2026, 1, 1) + datetime.timedelta(days=i) for i in range(days + HORIZON)]
    units = np.array([[3 + series + (dates[day].weekday() >= 5) * 4 for day in range(days)] for series in range(count)])
    return series_of(units, dates)


def series_of(units, dates):
    count = units.shape[0]
    ids = np.arange(1, count + 1)
    return Series(units=units, store_ids=ids, product_ids=ids + 100, category_ids=np.ones(count, dtype=int),
                  dates=dates, holidays=np.zeros(len(dates), dtype=bool))


def spiky_series(days=400, count=4):
    """形のない販売数。10 日に 1 日くらい、10 個売れる（ほかの日は 2 個）。95% 点は 10 個。"""
    dates = [datetime.date(2025, 1, 1) + datetime.timedelta(days=i) for i in range(days + HORIZON)]
    units = np.where(np.random.default_rng(1).random((count, days)) < 0.1, 10, 2)
    return series_of(units, dates)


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


def test_upper_gives_the_95_percent_point_of_each_day():
    series = spiky_series()
    predicted = forecast(series)
    high = upper(series, predicted)
    assert high.shape == (4, HORIZON)
    # 10 日に 1 日の 10 個は、予測（平均に近い）には少ししか入らず、95% 点には入る
    assert predicted.mean() < 4
    assert high.mean() > 8


def test_upper_is_raised_to_the_forecast_on_days_below_it():
    above = np.full((4, HORIZON), 50.0)
    assert np.array_equal(upper(spiky_series(), above, rounds=20), above)
