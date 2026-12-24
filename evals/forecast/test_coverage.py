"""発注点のカバー率（coverage.py。docs/adr/0053-reorder-point.md）。
  cd evals && ~/venv-forecaster/bin/python -m pytest forecast/test_coverage.py
"""
import datetime
import math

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


def test_T458_合計の95パーセント点の学習は_次の入庫の前の日までの合計を的にし_足す日数を入力に加える():
    days = 63  # 月曜から 9 週。入力がそろうのは、添字 55（日曜）から
    start = datetime.date(2026, 1, 5)
    past = compare.M.Series(units=np.vstack([np.full(days, 1), np.full(days, 10)]), store_ids=np.array([1, 1]),
                            product_ids=np.array([1, 2]), category_ids=np.array([1, 1]),
                            dates=[start + datetime.timedelta(days=d) for d in range(days)], holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((2, 7), dtype=bool)
    delivery[0, 0] = True  # 系列 0 は月曜に入庫
    delivery[1, 3] = True  # 系列 1 は木曜に入庫
    inputs, sums = coverage.window_training(past, delivery)
    # 窓の始まりの日（55〜62）ごとに、系列 0・1 の順。
    # 系列 0 は、56（前の日が日曜＝翌日が入庫）を入れない。系列 1 は、59（翌日が入庫）と、60 から（窓が 63 日目を越える）を入れない
    assert inputs[:, -1].tolist() == [1, 4, 3, 6, 2, 5, 1, 4, 3, 2, 1]  # 足す日数
    assert sums.tolist() == [1, 40, 30, 6, 20, 5, 10, 4, 3, 2, 1]  # 1 日 1 個と 10 個なので、日数 × 個数
    assert inputs.shape[1] == compare.M.features(past, [55]).shape[1] + 1


def test_T459_候補ごとに_カバー率と損失と発注点の平均を出し_今の式は今までの場所にも出す():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 月曜。起点の前の日（今日）は添字 59 ＝ 3/5（木）
    stock = np.full((3, days), 10)
    stock[1, 61] = 0  # 系列 1 は、窓の中で欠品
    series = compare.M.Series(units=np.full((3, days), 2), store_ids=np.array([1, 1, 1]), product_ids=np.array([1, 2, 3]),
                              category_ids=np.array([1, 1, 3]), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((3, 7), dtype=bool)
    delivery[:2, 0] = True  # 系列 0・1 は月曜 → 窓は 3 日、販売数は 6
    delivery[2, 4] = True  # 系列 2 は金曜 → 翌日なので除く
    predicted = np.full((3, compare.HORIZON), 2.0)
    daily = np.full((3, compare.HORIZON), 3.0)  # 日ごとの 95% 点。3 日で 9
    window = np.array([5.0, 6.0, 0.0])  # 合計の 95% 点
    found = coverage.coverage(series, stock, delivery, origin, predicted, daily, window)

    counts = ("count", "hit", "miss", "unknown")
    assert {k: found[k] for k in counts} == {"count": 2, "hit": 1, "miss": 0, "unknown": 1}  # 今の式（今までの場所）
    candidates = found["candidates"]
    assert list(candidates) == ["formula", "daily_q95", "window_q95", "formula_matched", "window_q95_matched"]
    assert {k: candidates["formula"][k] for k in counts} == {"count": 2, "hit": 1, "miss": 0, "unknown": 1}
    # 日ごとの 95% 点の合計は 9。販売数の 6 より 3 多いので、損失は 0.05 × 3
    assert candidates["daily_q95"]["mean_point"] == 9
    assert candidates["daily_q95"]["mean_safety"] == 3
    assert candidates["daily_q95"]["pinball"] == pytest.approx(0.15)
    assert set(candidates["daily_q95"]["by_category"]) == {"飲料"}
    # 合計の 95% 点は 5 と 6。系列 0 は 6 個売れて外れ、系列 1 は欠品で分からない
    assert {k: candidates["window_q95"][k] for k in counts} == {"count": 2, "hit": 0, "miss": 1, "unknown": 1}
    assert candidates["window_q95"]["pinball"] == pytest.approx(0.95 / 2)
    # 同じ在庫の量: 発注点の平均を、日ごとの 95% 点の合計の 9 にそろえる。今の式は安全在庫がないので、6 のまま
    assert candidates["window_q95_matched"]["mean_point"] == pytest.approx(9)
    assert candidates["formula_matched"]["mean_point"] == pytest.approx(6)
    # 予測の値を使った日は無い。足した日は 3 日 × 2 組
    assert (found["lifted_days"], found["window_days"]) == (0, 6)


def test_T479_次に発注できる入庫までの日数は_今日と入荷までの日数より後の最初の入庫まで():
    assert coverage.lead_days(np.array([1, 2, 6])).tolist() == [1, 2, 1]  # 乳製品（2）だけ 2 日
    # 今日は水曜（3）。系列 0 は月・木（1 日）、系列 1 は木（1 日）、系列 2 は金（2 日）、系列 3 は金（1 日）
    delivery = np.zeros((4, 7), dtype=bool)
    delivery[0, [0, 3]] = True
    delivery[1, 3] = True
    delivery[2, 4] = True
    delivery[3, 4] = True
    leads = np.array([1, 1, 2, 1])
    # 系列 0: 木（1 日後）は 1 日より後でないので、次の月（5 日後）。系列 1: 次の木（8 日後）。
    # 系列 2: 金（2 日後）は 2 日より後でないので、次の金（9 日後）。系列 3: 金（2 日後）
    assert coverage.days_to_orderable_delivery(3, delivery, leads).tolist() == [5, 8, 9, 2]


def test_T480_二乗和は_予測の合計に_日ごとの余裕の二乗和の平方根を足す():
    daily = np.array([[5.0, 1.0, 100.0], [9.0, 9.0, 9.0]])
    predicted = np.array([[2.0, 3.0, 50.0], [1.0, 1.0, 1.0]])
    # 系列 0 は 2 日を足す: 予測 2 ＋ 3、余裕は 3 と 0（95% 点が予測より小さい日）→ 5 ＋ √9。系列 1 は足す日がない
    assert coverage.root_sum_square(daily, predicted, np.array([3, 1])).tolist() == [8.0, 0.0]


def test_T481_外れ幅は_上から5パーセントの値を_件数に合わせて取る():
    assert coverage.upper_tail(np.arange(1.0, 20.0)) == 19.0  # n=19: ⌈20 × 0.95⌉ ＝ 19 番目
    assert coverage.upper_tail(np.arange(1.0, 41.0)) == 39.0  # n=40: ⌈41 × 0.95⌉ ＝ 39 番目
    assert coverage.upper_tail(np.array([3.0, 1.0, 2.0])) == 3.0  # n=3: ⌈3.8⌉ ＝ 4 は n を超えるので最大
    assert coverage.upper_tail(np.array([])) == 0.0  # 外れを測れないときは、足さない


def test_T481_CQRの外れは_販売数と95パーセント点の差を_予測の合計の平方根で割り_頭打ちの窓を除く():
    sold = np.array([10.0, 4.0, 30.0])
    points = np.array([6.0, 5.0, 20.0])
    expected = np.array([4.0, 0.25, 25.0])
    censored = np.array([False, False, True])
    # 1 つ目は (10 − 6) ÷ √4 ＝ 2。2 つ目は予測の合計が 1 未満なので √1 で割って −1。3 つ目は頭打ちで除く
    assert coverage.window_scores(sold, points, expected, censored).tolist() == [2.0, -1.0]
    # 起点の発注点は、元の値 ＋ 外れ幅 × √予測の合計（1 未満は 1）
    assert coverage.shifted(np.array([6.0, 5.0]), np.array([4.0, 0.25]), np.array([1.5, 2.0])).tolist() == [9.0, 7.0]


def test_T482_外れの並びは_窓の日数だけ続けて足し_欠品の日を含む並びを除く():
    residuals = np.array([1.0, -2.0, 3.0, 0.5, 2.0])
    expected = np.array([1.0, 1.0, 2.0, 2.0, 4.0])  # 日ごとの予測
    censored = np.array([False, False, False, True, False])
    # 2 日の並び: (0, 1) は −1 ÷ √2、(1, 2) は 1 ÷ √3。(2, 3) と (3, 4) は欠品の日を含むので除く
    assert coverage.block_scores(residuals, expected, censored, 2) == pytest.approx([-1 / np.sqrt(2), 1 / np.sqrt(3)])


def test_T483_次に発注できる入庫までの窓でも_候補ごとにカバー率を出し_翌日の入庫の組も入れる():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 月曜。起点の前の日（今日）は添字 59 ＝ 3/5（木）
    stock = np.full((3, days), 10)
    stock[1, 61] = 0  # 系列 1 は、窓の中で欠品
    series = compare.M.Series(units=np.full((3, days), 2), store_ids=np.array([1, 1, 1]), product_ids=np.array([1, 2, 3]),
                              category_ids=np.array([1, 2, 1]), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((3, 7), dtype=bool)
    delivery[0, 4] = True  # 系列 0（飲料・1 日）は金曜。翌日の金は 1 日より後でないので、次の金 → 窓は 7 日、販売数 14
    delivery[1, 0] = True  # 系列 1（乳製品・2 日）は月曜 → 4 日後なので、窓は 3 日、販売数 6
    delivery[2, 5] = True  # 系列 2（飲料・1 日）は土曜 → 2 日後なので、窓は 1 日、販売数 2
    predicted = np.full((3, compare.HORIZON), 2.0)
    daily = np.full((3, compare.HORIZON), 3.0)
    cqr = np.array([13.0, 7.0, 2.5])
    paths = np.array([15.0, 5.0, 2.0])
    found = coverage.lead_coverage(series, stock, delivery, origin, predicted, daily, cqr, paths)

    assert found["window_days"] == 11
    candidates = found["candidates"]
    assert list(candidates) == ["daily_q95", "rss", "cqr", "paths"]
    counts = ("count", "hit", "miss", "unknown")
    # 日ごとの 95% 点の合計は 21・9・3、二乗和は 14 ＋ √7・6 ＋ √3・2 ＋ 1。どちらも系列 0・2 は当たり、系列 1 は欠品で分からない
    assert {k: candidates["daily_q95"][k] for k in counts} == {"count": 3, "hit": 2, "miss": 0, "unknown": 1}
    assert candidates["daily_q95"]["mean_point"] == pytest.approx(11)
    assert {k: candidates["rss"][k] for k in counts} == {"count": 3, "hit": 2, "miss": 0, "unknown": 1}
    assert candidates["rss"]["mean_point"] == pytest.approx((14 + np.sqrt(7) + 6 + np.sqrt(3) + 3) / 3)
    # CQR は系列 0 が外れ（14 > 13）。外れの並びは系列 1 が外れ（6 > 5。発注点を超えたら、欠品でも外れ）
    assert {k: candidates["cqr"][k] for k in counts} == {"count": 3, "hit": 1, "miss": 1, "unknown": 1}
    assert {k: candidates["paths"][k] for k in counts} == {"count": 3, "hit": 2, "miss": 1, "unknown": 0}
    assert set(candidates["rss"]["by_category"]) == {"飲料", "乳製品"}


def test_T484_頭打ちも入れた形を_候補の後ろに足して同じ形で比べる():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 今日は 3/5（木）
    stock = np.full((1, days), 10)
    series = compare.M.Series(units=np.full((1, days), 2), store_ids=np.array([1]), product_ids=np.array([1]),
                              category_ids=np.array([1]), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((1, 7), dtype=bool)
    delivery[0, 5] = True  # 土曜 → 窓は 1 日、販売数 2
    predicted = np.full((1, compare.HORIZON), 2.0)
    daily = np.full((1, compare.HORIZON), 3.0)
    found = coverage.lead_coverage(series, stock, delivery, origin, predicted, daily, np.array([3.0]), np.array([3.0]),
                                   extra={"cqr_all": np.array([1.0]), "paths_all": np.array([2.0])})
    assert list(found["candidates"]) == ["daily_q95", "rss", "cqr", "paths", "cqr_all", "paths_all"]
    assert found["candidates"]["cqr_all"]["miss"] == 1  # 2 個売れて、発注点 1 を超えた
    assert found["candidates"]["paths_all"]["hit"] == 1
    assert found["candidates"]["paths_all"]["mean_point"] == 2.0


def test_T490_入荷までの日数は_データにあればそれを使い_無ければカテゴリの決め打ち():
    categories = np.array([1, 2, 6])
    assert coverage.series_leads({"lead_days": np.array([1, 1, 3])}, categories).tolist() == [1, 1, 3]
    assert coverage.series_leads({}, categories).tolist() == [1, 2, 1]  # 入荷までの日数の無い古いデータ（乳製品だけ 2 日）


def test_T490_次に発注できる入庫までの窓は_渡した入荷までの日数を使う():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 今日は 3/5（木）
    stock = np.full((1, days), 10)
    series = compare.M.Series(units=np.full((1, days), 2), store_ids=np.array([1]), product_ids=np.array([1]),
                              category_ids=np.array([1]), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((1, 7), dtype=bool)
    delivery[0, 5] = True  # 土曜。飲料の決め打ち（1 日）なら 2 日後で窓は 1 日。渡した 2 日なら次の土曜（9 日後）で窓は 8 日
    predicted = np.full((1, compare.HORIZON), 2.0)
    daily = np.full((1, compare.HORIZON), 3.0)
    found = coverage.lead_coverage(series, stock, delivery, origin, predicted, daily, np.array([3.0]), np.array([3.0]),
                                   leads=np.array([2]))
    assert found["window_days"] == 8
    assert found["candidates"]["daily_q95"]["mean_point"] == pytest.approx(24)


def test_T501_欠品のリスクは_アプリと同じ式で_窓の日ごとの確率の最大():
    # 系列 0: 在庫 3、1 日 2 個の予測、95% 点は予測 ＋ 1.645（ばらつき 1）。1 日目は 1 − Φ(0.5)、2 日目は 1 − Φ(−1.5 ÷ √2)
    # 系列 1: 同じ形で、2 日目の朝に 5 個届く → 2 日目は 1 − Φ(3.5 ÷ √2) なので、最大は 1 日目
    # 系列 2: ばらつきが 0（95% 点 ＝ 予測）。使える数 − 0.5 が予測の合計以下なら 100%
    stock0 = np.array([3, 3, 2])
    receipts = np.array([[0, 0], [0, 5], [0, 0]])
    predicted = np.array([[2.0, 2.0], [2.0, 2.0], [2.0, 2.0]])
    daily = np.array([[3.645, 3.645], [3.645, 3.645], [2.0, 2.0]])
    tail = lambda z: 0.5 * math.erfc(z / math.sqrt(2))
    risk = coverage.stockout_risk(stock0, receipts, predicted, daily, np.array([2, 2, 1]))
    assert risk == pytest.approx([tail(-1.5 / math.sqrt(2)), tail(0.5), 1.0])
    # 窓が 1 日なら、1 日目だけ
    assert coverage.stockout_risk(stock0[:1], receipts[:1], predicted[:1], daily[:1], np.array([1])) == pytest.approx([tail(0.5)])


def test_T501_当たりは_予測の帯ごとの予測の平均と実際の割合と_Brier():
    risk = np.array([0.0, 0.02, 0.3, 0.6, 1.0])
    event = np.array([False, True, False, True, True])
    found = coverage.risk_calibration(risk, event)
    assert found["count"] == 5
    assert found["base_rate"] == pytest.approx(0.6)
    assert found["brier"] == pytest.approx((0 + 0.98 ** 2 + 0.3 ** 2 + 0.4 ** 2 + 0) / 5)
    assert found["bins"] == [
        {"from": 0.0, "to": 0.05, "count": 2, "predicted": pytest.approx(0.01), "observed": pytest.approx(0.5)},
        {"from": 0.05, "to": 0.2, "count": 0, "predicted": None, "observed": None},
        {"from": 0.2, "to": 0.5, "count": 1, "predicted": pytest.approx(0.3), "observed": pytest.approx(0.0)},
        {"from": 0.5, "to": 1.0, "count": 2, "predicted": pytest.approx(0.8), "observed": pytest.approx(1.0)},
    ]


def test_T501_起点ごとに_在庫のある組の欠品のリスクと_次に発注できる入庫の前の日までに在庫が0になったかを比べる():
    origin, days = 60, 60 + compare.HORIZON
    start = datetime.date(2026, 1, 5)  # 今日は添字 59 ＝ 3/5（木）
    units = np.full((5, days), 2)
    stock = np.full((5, days), 10)
    stock[1, 59], stock[1, 60], units[1, 60] = 1, 0, 1  # 系列 1: 今日の在庫 1。翌日に 0 になる（欠品）
    stock[2, 59] = 0  # 系列 2: 今日もう欠品。測らない
    stock[3, 59], stock[3, 60] = 1, 4  # 系列 3: 今日の在庫 1。翌日の朝に 4 − 1 ＋ 2 ＝ 5 個届く（在庫の流れから出す）
    stock[4, 59], stock[4, 60] = 3, 1  # 系列 4: 今日の在庫 3、届く数なし、ばらつき 1 → 1 − Φ(0.5)
    series = compare.M.Series(units=units, store_ids=np.ones(5, dtype=int), product_ids=np.arange(1, 6),
                              category_ids=np.ones(5, dtype=int), dates=[start + datetime.timedelta(days=d) for d in range(days)],
                              holidays=np.zeros(days, dtype=int))
    delivery = np.zeros((5, 7), dtype=bool)
    delivery[:, 5] = True  # 土曜 → 2 日後なので、窓は 1 日（3/6）
    predicted = np.full((5, compare.HORIZON), 2.0)
    daily = np.full((5, compare.HORIZON), 2.0)
    daily[4] = 3.645
    found = coverage.risk_coverage(series, stock, delivery, origin, predicted, daily)

    tail = 0.5 * math.erfc(0.5 / math.sqrt(2))
    # 測るのは系列 0・1・3・4。リスクは 0・1・0・1 − Φ(0.5)、実際の欠品は系列 1 だけ
    assert found["count"] == 4
    assert found["base_rate"] == pytest.approx(0.25)
    assert found["brier"] == pytest.approx(tail ** 2 / 4)
    assert [b["count"] for b in found["bins"]] == [2, 0, 1, 1]
