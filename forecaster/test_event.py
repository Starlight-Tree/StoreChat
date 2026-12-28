"""行事の商品の予測（docs/adr/0079-event-order-deadline.md）: 去年までの同じ行事を、行事までの日数でそろえて使う。"""
import datetime

import numpy as np

from event import aligned, occurrences, upcoming

BEFORE, AFTER = 2, 1


def day(text):
    return datetime.date.fromisoformat(text)


def test_occurrences_line_up_a_moving_event_by_the_days_to_it():
    """T-638: 毎年動く行事も、行事の日を 0 として並べる。行のない日（扱っていない日）は NaN。until までに終わっていない回は入れない。"""
    sales = [  # 店舗・日・数
        (1, day("2024-07-23"), 5), (1, day("2024-07-24"), 20), (1, day("2024-07-25"), 8),
        (2, day("2024-07-22"), 1), (2, day("2024-07-23"), 9), (2, day("2024-07-24"), 40), (2, day("2024-07-25"), 16),
        (1, day("2025-07-18"), 7), (1, day("2025-07-19"), 22), (1, day("2025-07-20"), 8),
        (2, day("2025-07-18"), 11), (2, day("2025-07-19"), 38), (2, day("2025-07-20"), 14),
    ]
    events = [day("2024-07-24"), day("2025-07-19"), day("2026-07-26")]
    got = occurrences(sales, events, [1, 2], BEFORE, AFTER, until=day("2025-07-20"))
    nan = np.nan
    want = np.array([[[nan, 5, 20, 8], [1, 9, 40, 16]], [[nan, 7, 22, 8], [nan, 11, 38, 14]]])
    np.testing.assert_array_equal(got, want)
    assert occurrences(sales, events, [1, 2], BEFORE, AFTER, until=day("2025-07-19")).shape[0] == 1


def test_aligned_uses_the_shape_of_past_events_and_the_size_of_each_store():
    """T-638: 日ごとの形は全店舗の過去の回から、大きさは店舗ごとに出す。扱っていない日は数えない。"""
    shape = np.array([2.0, 10.0, 30.0, 12.0])
    history = np.array([[shape, 2 * shape], [shape, 2 * shape]])
    history[0, 0, 0] = np.nan  # 1 回目の店舗 1 は、最初の日の行が無い
    predicted, upper = aligned(history)
    assert predicted.shape == upper.shape == (2, 4)
    np.testing.assert_allclose(predicted[1] / predicted[0], 2, rtol=0.05)
    np.testing.assert_allclose(predicted[0], shape, rtol=0.1)
    assert (predicted.argmax(axis=1) == BEFORE).all()


def test_the_95_percent_point_is_exceeded_about_one_time_in_twenty():
    """T-638: 95% 点は、過去の回のばらつきから出す。予測より小さくならない。"""
    rng = np.random.default_rng(1)
    shape, sizes = np.array([3.0, 12.0, 60.0, 25.0]), np.linspace(0.7, 1.4, 40)
    truth = sizes[:, None] * shape
    predicted, upper = aligned(rng.poisson(truth, size=(2, *truth.shape)).astype(float))
    assert (upper >= predicted).all()
    exceeded = (rng.poisson(truth, size=(200, *truth.shape)) > upper).mean()
    assert 0.02 < exceeded < 0.08


def test_aligned_needs_a_past_event():
    """T-638: 過去の回が無い商品は、予測を出さない。"""
    assert aligned(np.empty((0, 2, 4))) is None


def test_upcoming_fills_every_day_of_the_horizon_with_zero_outside_the_season():
    """T-639: 先の horizon 日に扱う期間が入る行事の商品だけ、店舗×先の日の全部を返す。期間の外の日は 0。"""
    sales = {201: [(1, day("2025-12-22"), 6), (1, day("2025-12-23"), 9), (1, day("2025-12-24"), 30), (1, day("2025-12-25"), 12)],
             202: [(1, day("2026-02-14"), 40)], 203: []}
    products = {201: (5, BEFORE, AFTER), 202: (2, BEFORE, AFTER), 203: (9, BEFORE, AFTER)}
    events = {5: [day("2025-12-24"), day("2026-12-24")], 2: [day("2026-02-14"), day("2027-02-14")], 9: [day("2026-12-10")]}
    rows = upcoming(sales, products, events, [1], day("2026-11-30"), 28)
    assert {row[1] for row in rows} == {201}  # 202 は先の 28 日に入らず、203 は過去の回が無い
    assert [row[2] for row in rows] == [day("2026-12-01") + datetime.timedelta(days=i) for i in range(28)]
    sold = {row[2]: row[3] for row in rows}
    assert sold[day("2026-12-24")] == max(sold.values()) and round(sold[day("2026-12-24")]) == 30
    assert sold[day("2026-12-21")] == 0 and sold[day("2026-12-26")] == 0
    assert all(high >= units for *_, units, high in rows)
