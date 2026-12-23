"""発注点のカバー率（coverage.py。docs/adr/0053-reorder-point.md）。
  cd evals && ~/venv-forecaster/bin/python -m pytest forecast/test_coverage.py
"""
import datetime

import numpy as np
import pytest

from forecast import compare, coverage


def test_T453_次の入庫までの日数は_翌日から数えて最初の入庫の曜日まで():
    # 月・木に入庫する系列と、水だけの系列。今日は水曜（3）
    delivery = np.zeros((2, 7), dtype=bool)
    delivery[0, [0, 3]] = True
    delivery[1, 2] = True
    assert coverage.days_to_next_delivery(3, delivery).tolist() == [1, 7]


def test_T453_発注点は_アプリと同じ式():
    # 直近 56 日は 0 と 4 を交互（標本標準偏差は √(4 × 56 / 55)）。次の入庫まで 4 日 → 予測の先頭 3 日を足す
    past = np.tile([0, 4], 40)[None, :]
    predicted = np.array([[1.0, 2.0, 3.0, 100.0] + [0.0] * 24])
    point = coverage.reorder_points(past, predicted, np.array([4]))
    assert point[0] == pytest.approx(6 + 1.65 * np.sqrt(4 * 56 / 55) * np.sqrt(3))


def test_T454_欠品で頭打ちの組は_下限では外れ_上限では当たりに数える():
    sold = np.array([3, 9, 3, 2])
    points = np.array([5.0, 5.0, 5.0, 5.0])
    censored = np.array([False, True, True, False])
    found = coverage.judge(sold, points, censored)
    assert found == {"count": 4, "hit": 2, "miss": 1, "unknown": 1, "coverage_low": 0.5, "coverage_high": 0.75}


def test_T454_起点ごとのカバー率は_次の入庫が翌日の組を除き_カテゴリごとにも出る():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 月曜。起点の前の日（今日）は添字 59 ＝ 3/5（木）
    units = np.full((3, days), 2)
    stock = np.full((3, days), 10)
    stock[1, 61] = 0  # 系列 1 は、窓の中で欠品
    series = compare.M.Series(units=units, store_ids=np.array([1, 1, 1]), product_ids=np.array([1, 2, 3]),
                              category_ids=np.array([1, 1, 3]), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((3, 7), dtype=bool)
    delivery[:2, 0] = True  # 系列 0・1 は月曜 → 今日（木）から 4 日
    delivery[2, 4] = True  # 系列 2 は金曜 → 翌日なので除く
    predicted = np.full((3, compare.HORIZON), 2.0)
    found = coverage.coverage(series, stock, delivery, origin, predicted)
    # 窓は 3 日、販売数は 6、発注点は 6（ばらつき 0）。系列 0 は当たり、系列 1 は欠品で分からない
    assert {k: found[k] for k in ("count", "hit", "miss", "unknown")} == {"count": 2, "hit": 1, "miss": 0, "unknown": 1}
    assert set(found["by_category"]) == {"飲料"}


def test_T455_日ごとの95パーセント点の合計は_次の入庫の前の日まで足し_予測より小さい日は予測の値を使う():
    # 系列 0 は次の入庫まで 3 日（足すのは 2 日）、系列 1 は翌日（足す日がない）
    daily = np.array([[5.0, 1.0, 100.0], [9.0, 9.0, 9.0]])
    predicted = np.array([[2.0, 3.0, 50.0], [1.0, 1.0, 1.0]])
    points, lifted = coverage.sum_daily_quantile(daily, predicted, np.array([3, 1]))
    assert points.tolist() == [8.0, 0.0]  # 2 日目は、95% 点の 1 が予測の 3 より小さいので、3 を使う
    assert lifted == 1


def test_T456_分位点の損失は_多い分に0_95_少ない分に0_05を掛けた平均():
    # 1 組目は発注点より 10 多く売れ、2 組目は 10 少ない
    assert coverage.pinball(np.array([10, 0]), np.array([0.0, 10.0])) == pytest.approx((0.95 * 10 + 0.05 * 10) / 2)


def test_T457_同じ在庫の量は_発注点の平均が目標になるように倍率を掛ける():
    keep = np.array([True, True, False])  # 3 組目は、次の入庫が翌日
    expected = np.array([10.0, 20.0, 99.0])
    formula = np.array([12.0, 26.0, 99.0])  # 安全在庫は 2 と 6
    # 売れる見込みの平均 15 に、安全在庫の平均 4 を 2 倍して足すと、目標の 23
    assert coverage.stretch_safety(formula, expected, 23.0, keep)[:2].tolist() == [14.0, 32.0]
    # 発注点の平均 10 を 2.3 倍すると、目標の 23
    window = np.array([8.0, 12.0, 99.0])
    assert coverage.stretch_points(window, 23.0, keep)[:2].tolist() == pytest.approx([18.4, 27.6])


def test_T457_安全在庫がないときは_そのまま():
    points = np.array([10.0, 20.0])
    assert coverage.stretch_safety(points, points, 30.0, np.array([True, True])).tolist() == [10.0, 20.0]
