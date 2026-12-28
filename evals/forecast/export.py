"""評価用に、手元の DB の売上・気温・在庫・入庫の曜日・入荷までの日数を npz に取り出す（読み取りだけ。docs/adr/0054-mlflow-evals.md）。forecaster/run.py の load をそのまま使う。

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
    # 日の終わりの在庫と、入庫の曜日（月〜日）。発注点のカバー率に使う（coverage.py・docs/adr/0053-reorder-point.md）
    row_of = {(int(s), int(p)): i for i, (s, p) in enumerate(zip(series.store_ids, series.product_ids))}
    stock_end = np.zeros_like(series.units)
    with connection.cursor() as cursor:
        with cursor.copy("COPY (SELECT store_id, product_id, day_date, stock_end FROM inventory_daily) TO STDOUT") as copy:
            copy.set_types(["int2", "int4", "date", "int4"])
            for store, product, day, stock in copy.rows():
                if (store, product) in row_of:  # 行事の時期だけ扱う商品は、load が除いている（docs/adr/0079-event-order-deadline.md）
                    stock_end[row_of[store, product], (day - series.dates[0]).days] = stock
    schedule = {}
    for store, category, weekday in connection.execute("SELECT store_id, category_id, day_of_week FROM delivery_schedules"):
        schedule.setdefault((store, category), set()).add(weekday)
    delivery_days = np.array([[d in schedule.get((int(s), int(c)), ()) for d in range(1, 8)]
                              for s, c in zip(series.store_ids, series.category_ids)])
    # 商品ごとの入荷までの日数（docs/adr/0066-order-lead-time.md）。無い商品は 1 日
    lead_of = dict(connection.execute("SELECT product_id, lead_days FROM lead_times").fetchall())
    lead_days = np.array([lead_of.get(int(p), 1) for p in series.product_ids])
series_regions = np.array([regions.index(region_of_store[int(s)]) for s in series.store_ids])
np.savez_compressed(
    os.path.join(HERE, "data.npz"),
    units=series.units, store_ids=series.store_ids, product_ids=series.product_ids,
    category_ids=series.category_ids, dates=np.array([d.toordinal() for d in series.dates]),
    holidays=series.holidays, temp_mean=temp_mean, temp_normal=temp_normal, series_regions=series_regions,
    stock_end=stock_end, delivery_days=delivery_days, lead_days=lead_days)
print("units", series.units.shape, "dates", series.dates[0], series.dates[series.units.shape[1] - 1])
