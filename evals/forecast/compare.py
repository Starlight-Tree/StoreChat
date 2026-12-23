"""予測の方法の比較（読み取りだけ・本番に触れない。docs/adr/0054-mlflow-evals.md）。
同じデータ・同じ切り分け・同じ指標（商品ごとの RMSSE。forecaster/run.py の evaluate と同じ）で、予測の方法を比べる。

評価用の venv（chronos-forecasting と torch。~/venv-forecaster-eval）で流す。データ（npz）は export.py が手元の DB から作る:
  python evals/forecast/compare.py --methods naive7,naive364,lgbm,lgbm_year --origins 1068
  python evals/forecast/compare.py --methods chronos2,chronos3base --limit 200   # 動作確認（結果は保存しない）
  python evals/forecast/compare.py --methods ets,mstl,arima,timesfm3 --data data-new.npz --results results-new.json
  python evals/forecast/compare.py --methods lgbm,lgbm_normal,lgbm_wx   # 気温を足したとき（docs/adr/0057-weather.md）
  python evals/forecast/compare.py --methods lgbm_chronos2   # LightGBM と Chronos-2 の混ぜ合わせ（docs/adr/0055-seasonality.md）

結果は evals/forecast/results.json に足していく（方法×起点。Git には入れない）。MLflow への記録は log_results.py（MLflow の venv）。
GitHub Actions でも流せる（.github/workflows/forecast-eval.yml。docs/adr/0060-forecast-eval-on-actions.md）。
"""
import argparse
import datetime
import json
import os
import sys
import time
from dataclasses import replace

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.join(ROOT, "forecaster"))
import numpy as np

import model as M
from baseline import seasonal_naive
from metrics import rmsse

HORIZON = 28
ORIGINS = [731, 821, 912, 1004, 1040, 1068]  # 隠す 28 日の始まり（日の添字）。731＝2025-12-01（年末の季節）、1068＝2026-11-02
HERE = os.path.dirname(os.path.abspath(__file__))
RESULTS = os.path.join(HERE, "results.json")
CONTEXT = 1024
CATEGORY_DRINK = 1
CATEGORIES = {1: "飲料", 2: "乳製品", 3: "青果", 4: "惣菜", 5: "菓子", 6: "日用品"}  # backend/internal/seed/catalog.go と同じ
BLEND_WEIGHTS = (0.1, 0.2, 0.3, 0.5, 0.7)  # 混ぜ合わせの Chronos-2 の割合。0 は lgbm、1 は chronos2 と同じなので、別に測る
FORECAST_DAYS = 10  # 気温の予報が使えるのは、先の 10 日まで（docs/adr/0057-weather.md）
WEATHER = None  # 日平均気温と平年値（地域×日。℃）と、系列ごとの地域。npz に気温があるときだけ


def load(name="data.npz"):
    global WEATHER
    z = np.load(os.path.join(HERE, name))
    dates = [datetime.date.fromordinal(int(o)) for o in z["dates"]]
    if "temp_mean" in z:
        WEATHER = (z["temp_mean"], z["temp_normal"], z["series_regions"])
    return M.Series(units=z["units"], store_ids=z["store_ids"], product_ids=z["product_ids"],
                    category_ids=z["category_ids"], dates=dates, holidays=z["holidays"])


def naive7(past):
    return seasonal_naive(past.units, HORIZON).astype(float)


def naive364(past):
    """1 年前（52 週前）の同じ曜日の販売数をそのまま使う。"""
    days = past.units.shape[1]
    return past.units[:, days - 364:days - 364 + HORIZON].astype(float)


def lgbm(past):
    return M.forecast(past)


def lgbm_year(past):
    """今の LightGBM に、364 日前（1 年前の同じ曜日）のラグを足したもの。"""
    old = (M.LAGS, M.FIRST_TARGET)
    M.LAGS = (28, 35, 42, 49, 364)
    M.FIRST_TARGET = 364
    try:
        return M.forecast(past)
    finally:
        M.LAGS, M.FIRST_TARGET = old


def forecast_sigma(lead):
    """気温の予報の外れ（℃）。先へ行くほど大きい（docs/adr/0057-weather.md の評価と同じ）。"""
    return 0.7 + 0.25 * lead


def weather_columns(variant, targets, leads):
    """日×系列の順（M.features と同じ）で、気温の列を返す。leads[i] は targets[i] の予報の先の日数（1〜28）。
    normal は平年値だけ。wx は、予報の気温・予報の平年との差（10 日より先は分からない）・先の日数・予報を出した日までの 28 日の平年との差。"""
    mean, normal, region = WEATHER
    anomaly = np.nan_to_num(mean - normal)
    noise = np.random.default_rng(20261223).normal(size=anomaly.shape)  # 予報の外れの種。毎回同じ
    total = np.concatenate([np.zeros((anomaly.shape[0], 1)), np.cumsum(anomaly, axis=1)], axis=1)
    blocks = []
    for day, lead in zip(targets, leads):
        if variant == "normal":
            blocks.append(normal[region, day][:, None])
            continue
        predicted = anomaly[region, day] + forecast_sigma(lead) * noise[region, day] if lead <= FORECAST_DAYS \
            else np.full(len(region), np.nan)
        origin = day - lead  # 予報を出した日。この日の前日までの気温が分かっている
        first = max(origin - 28, 0)
        past = (total[region, origin] - total[region, first]) / max(origin - first, 1)
        blocks.append(np.column_stack([normal[region, day] + np.nan_to_num(predicted), predicted, np.full(len(region), lead), past]))
    return np.concatenate(blocks)


def lgbm_weather(variant, past):
    """今の LightGBM に、気温の列を足したもの（docs/adr/0057-weather.md）。"""
    import lightgbm as lgb

    days = past.units.shape[1]
    targets = np.arange(max(M.FIRST_TARGET, days - M.TRAIN_DAYS), days)
    sold = past.units[:, targets].T.reshape(-1)
    train = np.hstack([M.features(past, targets), weather_columns(variant, targets, targets % HORIZON + 1)])
    booster = lgb.train(M.PARAMS, lgb.Dataset(train, label=sold, categorical_feature=M.CATEGORICAL), num_boost_round=M.ROUNDS)
    future = np.arange(days, days + HORIZON)
    test = np.hstack([M.features(past, future), weather_columns(variant, future, future - days + 1)])
    return np.clip(booster.predict(test), 0, None).reshape(HORIZON, -1).T


_pipelines = {}


def chronos(repo, past):
    import torch
    from chronos import BaseChronosPipeline

    torch.set_num_threads(os.cpu_count() or 4)
    if repo not in _pipelines:
        _pipelines[repo] = BaseChronosPipeline.from_pretrained(repo, device_map="cpu", dtype=torch.float32)
    pipe = _pipelines[repo]
    inputs = [torch.tensor(row[-CONTEXT:], dtype=torch.float32) for row in past.units]
    quantiles, mean = pipe.predict_quantiles(inputs, prediction_length=HORIZON, quantile_levels=[0.5])
    out = np.stack([np.asarray(m, dtype=float).reshape(-1)[-HORIZON:] for m in mean])
    return np.clip(out, 0, None)


def classical(make_model, past):
    """古典の統計モデル（statsforecast）。系列ごとに、全部の履歴で当てはめる。"""
    import pandas as pd
    from statsforecast import StatsForecast

    count, days = past.units.shape
    frame = pd.DataFrame({
        "unique_id": np.repeat(np.arange(count), days),
        "ds": np.tile(np.arange(days), count),
        "y": past.units.reshape(-1).astype(float),
    })
    forecast = StatsForecast(models=[make_model()], freq=1, n_jobs=os.cpu_count() or 4).forecast(df=frame, h=HORIZON)
    column = [c for c in forecast.columns if c not in ("unique_id", "ds")][0]
    out = forecast.sort_values(["unique_id", "ds"])[column].to_numpy().reshape(count, HORIZON)
    return np.clip(out, 0, None)


def ets():
    from statsforecast.models import AutoETS
    return AutoETS(season_length=7)


def mstl():
    """週（7 日）と年（365 日）の 2 つの周期に分け、残りの傾きは ETS で伸ばす。"""
    from statsforecast.models import MSTL, AutoETS
    return MSTL(season_length=[7, 365], trend_forecaster=AutoETS(model="ZZN"))


def arima():
    """SARIMA（週の周期）。日次では、年の周期（365）は持てない。"""
    from statsforecast.models import AutoARIMA
    return AutoARIMA(season_length=7)


def timesfm3(past):
    import torch
    from timesfm3 import TimesFM3Forecaster

    torch.set_num_threads(os.cpu_count() or 4)
    if "timesfm3" not in _pipelines:
        _pipelines["timesfm3"] = TimesFM3Forecaster.from_pretrained("google/timesfm-3.0-pytorch", device="cpu")
    contexts = [row[-CONTEXT:].astype(np.float32) for row in past.units]
    outputs = _pipelines["timesfm3"].predict_batch(contexts, horizon=HORIZON)
    out = np.stack([np.asarray(o.forecast, dtype=float).reshape(-1)[:HORIZON] for o in outputs])
    return np.clip(out, 0, None)


def lgbm_chronos2(past):
    """LightGBM と Chronos-2 の予測を 1 回ずつ作り、w × Chronos-2 ＋ (1 − w) × LightGBM を、割合 w ごとに返す。
    w は、探索用の起点（731・912・1040）の平均で選び、確認用の起点（821・1004・1068）で確かめる（docs/adr/0055-seasonality.md）。"""
    lgbm_part, chronos_part = METHODS["lgbm"](past), METHODS["chronos2"](past)
    return {f"lgbm_chronos2_w{round(w * 100):02d}": w * chronos_part + (1 - w) * lgbm_part for w in BLEND_WEIGHTS}


METHODS = {
    "naive7": naive7,
    "naive364": naive364,
    "lgbm": lgbm,
    "lgbm_year": lgbm_year,
    "chronos2": lambda past: chronos("amazon/chronos-2", past),
    "chronos3base": lambda past: chronos("amazon/chronos-3-base", past),
    "ets": lambda past: classical(ets, past),
    "mstl": lambda past: classical(mstl, past),
    "arima": lambda past: classical(arima, past),
    "timesfm3": timesfm3,
    "lgbm_normal": lambda past: lgbm_weather("normal", past),
    "lgbm_wx": lambda past: lgbm_weather("wx", past),
    "lgbm_chronos2": lgbm_chronos2,  # 1 つの名前で、割合ごとの結果（lgbm_chronos2_w10 など）を返す
}


def product_rmsse(series, origin, predicted, window, category=None):
    """商品ごとの RMSSE の平均。先の window 日まで。category を渡すと、そのカテゴリの商品だけ。"""
    actual = series.units[:, origin:origin + window]
    history = series.units[:, :origin]
    values = []
    for product in np.unique(series.product_ids):
        rows = series.product_ids == product
        if category is not None and int(series.category_ids[rows][0]) != category:
            continue
        value = rmsse(history[rows].sum(axis=0), actual[rows].sum(axis=0), predicted[rows][:, :window].sum(axis=0))
        if value is not None:
            values.append(value)
    return float(np.mean(values))


def category_rmsse(series, origin, predicted):
    """カテゴリごとの、商品ごとの RMSSE の平均（先の 28 日）。RMSSE を出せる商品が無いカテゴリは出さない。"""
    actual = series.units[:, origin:origin + HORIZON]
    history = series.units[:, :origin]
    values = {}
    for product in np.unique(series.product_ids):
        rows = series.product_ids == product
        value = rmsse(history[rows].sum(axis=0), actual[rows].sum(axis=0), predicted[rows].sum(axis=0))
        if value is not None:
            values.setdefault(CATEGORIES[int(series.category_ids[rows][0])], []).append(value)
    return {name: float(np.mean(values[name])) for name in CATEGORIES.values() if name in values}


def score(series, origin, predicted):
    """rmsse・wape・bias は先の 28 日。rmsse_h7 は先の 7 日、rmsse_drink は飲料だけ（気温の比べ。docs/adr/0057-weather.md）。
    rmsse_by_category は、カテゴリごとの rmsse（docs/adr/0055-seasonality.md）。"""
    actual = series.units[:, origin:origin + HORIZON]
    total = float(actual.sum())
    return {
        "rmsse": product_rmsse(series, origin, predicted, HORIZON),
        "wape": float(np.abs(actual - predicted).sum() / total),
        "bias": float((predicted.sum() - total) / total),
        "rmsse_h7": product_rmsse(series, origin, predicted, 7),
        "rmsse_drink": product_rmsse(series, origin, predicted, HORIZON, CATEGORY_DRINK),
        "rmsse_drink_h7": product_rmsse(series, origin, predicted, 7, CATEGORY_DRINK),
        "rmsse_by_category": category_rmsse(series, origin, predicted),
    }


def main():
    global CONTEXT, WEATHER
    parser = argparse.ArgumentParser()
    parser.add_argument("--methods", default="naive7,naive364,lgbm,lgbm_year")
    parser.add_argument("--origins", default=",".join(map(str, ORIGINS)))
    parser.add_argument("--data", default="data.npz")
    parser.add_argument("--results", default="results.json")
    parser.add_argument("--context", type=int, default=CONTEXT)
    parser.add_argument("--limit", type=int, default=0, help="動作確認用: 先頭の系列だけ（結果は保存しない）")
    args = parser.parse_args()

    CONTEXT = args.context
    results_path = os.path.join(HERE, args.results)
    series = load(args.data)
    if args.limit:
        series = replace(series, units=series.units[:args.limit], store_ids=series.store_ids[:args.limit],
                         product_ids=series.product_ids[:args.limit], category_ids=series.category_ids[:args.limit])
        if WEATHER is not None:
            WEATHER = (WEATHER[0], WEATHER[1], WEATHER[2][:args.limit])
    results = json.load(open(results_path)) if os.path.exists(results_path) and not args.limit else {}
    for origin in [int(o) for o in args.origins.split(",")]:
        past = replace(series, units=series.units[:, :origin])
        for name in args.methods.split(","):
            started = time.time()
            predicted = METHODS[name](past)
            seconds = time.time() - started
            # 1 つの名前で、いくつかの結果を返す方式がある（lgbm_chronos2）。秒は、どれも全体の時間
            for output, values in (predicted.items() if isinstance(predicted, dict) else [(name, predicted)]):
                result = score(series, origin, values) | {"seconds": round(seconds, 1)}
                print(f"origin={origin} ({series.dates[origin]}) {output:13s} {result}", flush=True)
                if not args.limit:
                    results.setdefault(output, {})[str(origin)] = result
                    json.dump(results, open(results_path, "w"), indent=1)


if __name__ == "__main__":
    main()
