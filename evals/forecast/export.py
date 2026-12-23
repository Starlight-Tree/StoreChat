"""評価用に、手元の DB の売上と気温を npz に取り出す（読み取りだけ。docs/adr/0054-mlflow-evals.md）。forecaster/run.py の load をそのまま使う。

開発コンテナで: cd forecaster && DATABASE_URL=... python ../evals/forecast/export.py（データは evals/forecast/data.npz。Git には入れない）
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(HERE)), "forecaster"))

import numpy as np
import psycopg

from run import load

with psycopg.connect(os.environ["DATABASE_URL"], autocommit=True) as connection:
    series = load(connection)
    # 気温（docs/adr/0062-weather.md）。地域×日の ℃。表に無い日（予測する先の日）は NaN
    region_of_store = dict(connection.execute("SELECT store_id, region_id FROM stores").fetchall())
    regions = sorted(set(region_of_store.values()))
    index = {d: i for i, d in enumerate(series.dates)}
    temp_mean = np.full((len(regions), len(series.dates)), np.nan)
    temp_normal = np.full((len(regions), len(series.dates)), np.nan)
    for day, region, mean, normal in connection.execute(
            "SELECT day_date, region_id, mean_temp_tenths, normal_temp_tenths FROM weather_daily"):
        if day in index:
            temp_mean[regions.index(region), index[day]] = mean / 10
            temp_normal[regions.index(region), index[day]] = normal / 10
series_regions = np.array([regions.index(region_of_store[int(s)]) for s in series.store_ids])
np.savez_compressed(
    os.path.join(HERE, "data.npz"),
    units=series.units, store_ids=series.store_ids, product_ids=series.product_ids,
    category_ids=series.category_ids, dates=np.array([d.toordinal() for d in series.dates]),
    holidays=series.holidays, temp_mean=temp_mean, temp_normal=temp_normal, series_regions=series_regions)
print("units", series.units.shape, "dates", series.dates[0], series.dates[series.units.shape[1] - 1])
