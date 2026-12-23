"""LightGBM の予測。全部の商品×店舗を、1 つのモデルで学ぶ（docs/adr/0012-forecasting.md）。"""
import datetime
from dataclasses import dataclass

import lightgbm as lgb
import numpy as np

HORIZON = 28
LAGS = (28, 35, 42, 49)  # 同じ曜日。28 日以上前なので、予測する 28 日のどの日でも分かっている
WINDOWS = (7, 28)  # 28 日前までの平均を取る日数
FIRST_TARGET = HORIZON - 1 + max(WINDOWS)  # これより前の日は、入力がそろわない
TRAIN_DAYS = 730  # 学習に使うのは、直近の 2 年（年の波を 2 回見る）
ROUNDS = 400

PARAMS = {
    "objective": "tweedie",  # 0 の日が多い数に向く
    "tweedie_variance_power": 1.1,
    "learning_rate": 0.05,
    "num_leaves": 63,
    "min_data_in_leaf": 100,
    "seed": 20261130,
    "deterministic": True,
    "force_col_wise": True,
    "verbosity": -1,
}
CATEGORICAL = [0, 1, 2]  # 店舗・商品・カテゴリ
# 日ごとの 95% 点（多めに売れたときの数。docs/adr/0064-reorder-quantile.md）。予測と同じ設定で、目的だけを分位点回帰にする
UPPER_PARAMS = {key: value for key, value in PARAMS.items() if not key.startswith("tweedie")} | {
    "objective": "quantile", "alpha": 0.95}


@dataclass
class Series:
    """商品×店舗ごとの、日ごとの販売数。dates と holidays は、予測する 28 日分まで持つ。"""

    units: np.ndarray  # 系列×日
    store_ids: np.ndarray
    product_ids: np.ndarray
    category_ids: np.ndarray
    dates: list[datetime.date]
    holidays: np.ndarray


def features(series, targets):
    """targets の日（dates の添字）の入力を、日×系列の順に並べて返す。使う販売数は、28 日以上前だけ。"""
    count = series.units.shape[0]
    total = np.concatenate([np.zeros((count, 1)), np.cumsum(series.units, axis=1)], axis=1)
    blocks = []
    for day in targets:
        date = series.dates[day]
        calendar = np.tile([date.weekday(), date.month, date.day, series.holidays[day]], (count, 1))
        known = day - HORIZON + 1  # この日より前の販売数は、使ってよい
        lags = [series.units[:, day - lag] for lag in LAGS]
        means = [(total[:, known] - total[:, known - window]) / window for window in WINDOWS]
        blocks.append(np.column_stack(
            [series.store_ids, series.product_ids, series.category_ids, calendar, *lags, *means]))
    return np.concatenate(blocks).astype(np.float32)


def forecast(series, rounds=ROUNDS):
    """series の最後の日までで学び、その先の 28 日の販売数を、系列×日で返す。"""
    return learn(series, PARAMS, rounds)


def upper(series, predicted, rounds=ROUNDS):
    """forecast と同じ系列×日の、日ごとの 95% 点。予測 predicted より小さい日は、予測の値に上げる。"""
    return np.maximum(learn(series, UPPER_PARAMS, rounds), predicted)


def learn(series, params, rounds):
    """series の最後の日までで params のモデルを学び、その先の 28 日を、系列×日で返す（0 未満は 0）。"""
    days = series.units.shape[1]
    targets = np.arange(max(FIRST_TARGET, days - TRAIN_DAYS), days)
    sold = series.units[:, targets].T.reshape(-1)  # features と同じ、日×系列の順
    dataset = lgb.Dataset(features(series, targets), label=sold, categorical_feature=CATEGORICAL)
    booster = lgb.train(params, dataset, num_boost_round=rounds)

    predicted = booster.predict(features(series, np.arange(days, days + HORIZON)))
    return np.clip(predicted, 0, None).reshape(HORIZON, -1).T
