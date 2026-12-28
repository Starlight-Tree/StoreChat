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


def test_save_puts_the_event_products_in_the_same_run():
    """T-639: 行事の商品の予測は、ほかの商品と同じ回・同じ列に入る。"""
    connection = FakeConnection()
    event = (3, 205, datetime.date(2026, 12, 24), 30.0, 41.5)
    run.save(connection, sample_series(count=1), datetime.date(2026, 11, 30), np.full((1, HORIZON), 3.0), np.full((1, HORIZON), 5.0), {}, [event])
    (_, rows), = connection.cursor_.copies.items()
    assert len(rows) == HORIZON + 1
    assert rows[-1] == (7, 3, 205, datetime.date(2026, 12, 24), "30.000", "41.500")


class FakeLoadConnection:
    """load が読む DB の偽物。商品 101 が今の商品、201 が行事の商品（docs/adr/0079-event-order-deadline.md）。"""

    days = [datetime.date(2026, 11, 29), datetime.date(2026, 11, 30)]

    def execute(self, sql, params=None):
        rows = {
            "min(day_date)": [(self.days[0], self.days[-1])],
            "CROSS JOIN products": [(1, 101, 1), (1, 201, 5), (2, 101, 1), (2, 201, 5)],
            "event_products": [(201,)],
            "calendar_days": [],
        }
        return FakeRows(next(found for part, found in rows.items() if part in sql))

    def cursor(self):
        return contextlib.nullcontext(self)

    def copy(self, sql):
        sales = [(1, 101, self.days[0], 3), (1, 201, self.days[0], 40), (2, 101, self.days[1], 5), (2, 201, self.days[1], 60)]
        return contextlib.nullcontext(FakeSales(sales))


class FakeRows(list):
    def fetchone(self):
        return self[0]

    def fetchall(self):
        return list(self)


class FakeSales:
    def __init__(self, sales):
        self.sales = sales

    def set_types(self, names):
        pass

    def rows(self):
        return self.sales


def test_load_leaves_out_the_event_products():
    """T-637: 行事の時期だけ扱う商品は、今の予測の学習と予測に入れない（今の商品の予測を変えない）。"""
    series = run.load(FakeLoadConnection())
    assert series.product_ids.tolist() == [101, 101]
    assert series.store_ids.tolist() == [1, 2]
    assert series.units.tolist() == [[3, 0], [0, 5]]
