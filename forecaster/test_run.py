"""予測を DB に入れる形を確かめる。DB は、入れた行を覚えるだけの偽物。"""
import contextlib
import datetime

import numpy as np

import run
from model import HORIZON
from test_model import sample_series


class FakeCopy:
    def __init__(self, rows):
        self.rows = rows

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False

    def write_row(self, row):
        self.rows.append(row)


class FakeCursor:
    def __init__(self):
        self.copies = {}  # COPY の文 → 入れた行

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False

    def execute(self, sql, params=None):
        return self

    def fetchone(self):
        return (7,)  # 新しい run_id

    def copy(self, sql):
        return FakeCopy(self.copies.setdefault(sql, []))

    def executemany(self, sql, rows):
        pass


class FakeConnection:
    def __init__(self):
        self.cursor_ = FakeCursor()

    def transaction(self):
        return contextlib.nullcontext()

    def cursor(self):
        return self.cursor_


def test_save_puts_the_95_percent_point_in_the_same_row_as_the_forecast():
    series = sample_series(count=2)
    predicted = np.full((2, HORIZON), 3.0)
    high = np.full((2, HORIZON), 5.25)
    connection = FakeConnection()

    run.save(connection, series, datetime.date(2026, 11, 30), predicted, high, {})

    (sql, rows), = connection.cursor_.copies.items()
    columns = sql[sql.index("(") + 1:sql.index(")")].split(", ")
    assert len(rows) == 2 * HORIZON
    first = dict(zip(columns, rows[0]))
    assert first["target_date"] == datetime.date(2026, 12, 1)
    assert first["predicted_units"] == "3.000"
    assert first["upper_units"] == "5.250"
