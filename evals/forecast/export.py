"""評価用に、手元の DB の売上を npz に取り出す（読み取りだけ。docs/adr/0054-mlflow-evals.md）。forecaster/run.py の load をそのまま使う。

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
np.savez_compressed(
    os.path.join(HERE, "data.npz"),
    units=series.units, store_ids=series.store_ids, product_ids=series.product_ids,
    category_ids=series.category_ids, dates=np.array([d.toordinal() for d in series.dates]),
    holidays=series.holidays)
print("units", series.units.shape, "dates", series.dates[0], series.dates[series.units.shape[1] - 1])
