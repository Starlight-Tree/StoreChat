"""予測を DB に入れる形を確かめる。DB は、入れた行を覚えるだけの偽物。"""
import contextlib
import datetime

import numpy as np
import pytest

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


class FakeDatabase(FakeConnection):
    """main が開く接続の偽物。売上は 2026-12-01 まで。trained は、もう入っている予測の、学習の最後の日。"""

    def __init__(self, trained):
        super().__init__()
        self.trained = trained

    def __enter__(self):
        return self

    def __exit__(self, *args):
        return False

    def execute(self, sql, params=None):
        last = datetime.date(2026, 12, 1)
        if "forecast_runs" in sql:
            return FakeRows([(1,)] if last in self.trained else [None])
        assert "max(day_date)" in sql, f"予測が入っているかを見る前に、ほかの表を読んでいる: {sql}"
        return FakeRows([(last,)])


class Loaded(Exception):
    """load まで進んだ印。"""


def start(monkeypatch, trained, *arguments):
    def load(connection):
        raise Loaded

    monkeypatch.setenv("DATABASE_URL", "postgres://unused")
    monkeypatch.setattr(run.psycopg, "connect", lambda *args, **options: FakeDatabase(trained))
    monkeypatch.setattr(run, "load", load)
    monkeypatch.setattr(run.sys, "argv", ["run.py", *arguments])
    run.main()


def test_main_ends_without_reading_the_sales_when_the_forecast_is_there(monkeypatch, capsys):
    """T-737: データの最後の日までの予測が入っていれば、売上を読まずに終わる（docs/adr/0089-forecast-after-batch.md）。"""
    start(monkeypatch, [datetime.date(2026, 12, 1)])
    assert "2026-12-01 までの予測は、入っています。" in capsys.readouterr().out


def test_main_makes_the_forecast_when_it_is_missing_or_forced(monkeypatch):
    """T-737: 予測が前の日までしか入っていないときと、--force のときは、作る。"""
    with pytest.raises(Loaded):
        start(monkeypatch, [datetime.date(2026, 11, 30)])
    with pytest.raises(Loaded):
        start(monkeypatch, [datetime.date(2026, 12, 1)], "--force")


class RecordingCursor(FakeCursor):
    def __init__(self, steps):
        super().__init__()
        self.steps = steps

    def execute(self, sql, params=None):
        self.steps.append((" ".join(sql.split()), params))
        return self


class RecordingConnection(FakeConnection):
    """流した SQL と、処理のまとまりの始まりと終わりを、順に覚える。"""

    def __init__(self):
        self.steps = []
        self.cursor_ = RecordingCursor(self.steps)

    @contextlib.contextmanager
    def transaction(self):
        self.steps.append(("BEGIN", None))
        yield
        self.steps.append(("COMMIT", None))


def test_save_drops_the_runs_older_than_the_newest_seven():
    """T-738: 保存と同じ処理の中で、新しい 7 回より古い回を消す。"""
    connection = RecordingConnection()
    run.save(connection, sample_series(count=1), datetime.date(2026, 12, 1), np.full((1, HORIZON), 3.0), np.full((1, HORIZON), 5.0), {})
    names = [sql.split(" (")[0] for sql, _ in connection.steps]
    assert names[0] == "BEGIN" and names[1] == "INSERT INTO forecast_runs" and names[-1] == "COMMIT"
    (sql, params), = [step for step in connection.steps if step[0].startswith("DELETE")]
    assert sql.startswith("DELETE FROM forecast_runs WHERE run_id NOT IN")
    assert "ORDER BY trained_until DESC, run_id DESC" in sql  # 画面と API が選ぶ「最新の回」と同じ並び
    assert params == (7,)


def test_main_is_not_connected_while_it_learns(monkeypatch, capsys):
    """T-743: 学習の間は、DB につながない。読む接続を閉じてから学習し、保存のときに、つなぎ直す（docs/adr/0089-forecast-after-batch.md）。"""
    steps = []

    class Watched(FakeDatabase):
        def __enter__(self):
            steps.append("つなぐ")
            return self

        def __exit__(self, *args):
            steps.append("切る")
            return False

    def step(name, result):
        def run_step(*args, **options):
            steps.append(name)
            return result
        return run_step

    series = sample_series(count=1)
    monkeypatch.setenv("DATABASE_URL", "postgres://unused")
    monkeypatch.setattr(run.psycopg, "connect", lambda *args, **options: Watched([]))
    monkeypatch.setattr(run, "load", step("読む", series))
    monkeypatch.setattr(run.event, "read", step("読む", ({}, {}, {})))
    monkeypatch.setattr(run, "evaluate", step("学習", {101: (0.8, 1.0)}))
    monkeypatch.setattr(run, "forecast", step("学習", np.full((1, HORIZON), 3.0)))
    monkeypatch.setattr(run, "upper", step("学習", np.full((1, HORIZON), 5.0)))
    monkeypatch.setattr(run, "save", step("保存", 7))
    monkeypatch.setattr(run.sys, "argv", ["run.py"])
    run.main()
    assert steps == ["つなぐ", "読む", "読む", "切る", "学習", "学習", "学習", "つなぐ", "保存", "切る"]
    assert "run_id 7" in capsys.readouterr().out
