"""予測の方法の比較（compare.py。docs/adr/0055-seasonality.md・0060-forecast-eval-on-actions.md）。

LightGBM が要るので、予測の venv で流す（評価の venv-mlflow には入っていない）:
  cd evals && ~/venv-forecaster/bin/python -m pytest forecast/test_compare.py
"""
import datetime
import json
import sys
from dataclasses import replace

import numpy as np
import pytest

from forecast import compare
from metrics import rmsse

ORIGIN = 40
DAYS = ORIGIN + compare.HORIZON
WEIGHTS = {"lgbm_chronos2_w10": 0.1, "lgbm_chronos2_w20": 0.2, "lgbm_chronos2_w30": 0.3,
           "lgbm_chronos2_w50": 0.5, "lgbm_chronos2_w70": 0.7}


def make_series():
    """商品 1 は 2 店舗・商品 2 は 1 店舗（どちらも飲料）、商品 3 は青果、商品 4 は菓子で、売れた日がない（RMSSE が出せない）。"""
    rng = np.random.default_rng(1)
    units = rng.integers(0, 9, size=(5, DAYS))
    units[4] = 0
    start = datetime.date(2026, 1, 1)
    return compare.M.Series(
        units=units, store_ids=np.array([1, 2, 1, 1, 1]), product_ids=np.array([1, 1, 2, 3, 4]),
        category_ids=np.array([1, 1, 1, 3, 5]), dates=[start + datetime.timedelta(days=d) for d in range(DAYS)],
        holidays=np.zeros(DAYS, dtype=int))


def predictions(seed):
    return np.random.default_rng(seed).uniform(0, 8, size=(5, compare.HORIZON))


def product_value(series, rows, predicted):
    return rmsse(series.units[rows, :ORIGIN].sum(axis=0), series.units[rows, ORIGIN:].sum(axis=0), predicted[rows].sum(axis=0))


def test_T451_カテゴリごとに_商品のRMSSEの平均が残り_商品の無いカテゴリは出ない():
    series = make_series()
    predicted = predictions(2)
    result = compare.score(series, ORIGIN, predicted)
    drink = np.mean([product_value(series, [0, 1], predicted), product_value(series, [2], predicted)])
    assert result["rmsse_by_category"] == pytest.approx({"飲料": drink, "青果": product_value(series, [3], predicted)})


@pytest.fixture
def fakes(monkeypatch):
    """LightGBM と Chronos-2 の代わりに、決まった予測を返す（呼ばれた回数を数える）。"""
    calls = {"lgbm": 0, "chronos2": 0}
    lgbm, chronos2 = predictions(3), predictions(4)

    def fake(name, value):
        def run(past):
            calls[name] += 1
            assert past.units.shape[1] == ORIGIN
            return value
        return run

    monkeypatch.setitem(compare.METHODS, "lgbm", fake("lgbm", lgbm))
    monkeypatch.setitem(compare.METHODS, "chronos2", fake("chronos2", chronos2))
    return calls, lgbm, chronos2


def test_T452_混ぜ合わせは_2つの予測を1回ずつ作り_割合ごとに混ぜる(fakes):
    calls, lgbm, chronos2 = fakes
    series = make_series()
    mixed = compare.METHODS["lgbm_chronos2"](replace(series, units=series.units[:, :ORIGIN]))
    assert calls == {"lgbm": 1, "chronos2": 1}
    assert set(mixed) == set(WEIGHTS)
    for name, w in WEIGHTS.items():
        np.testing.assert_allclose(mixed[name], w * chronos2 + (1 - w) * lgbm)


def test_T452_混ぜ合わせの結果は_割合ごとに別の方式として_ファイルに残る(fakes, tmp_path, monkeypatch):
    calls, lgbm, chronos2 = fakes
    series = make_series()
    data, results = tmp_path / "data.npz", tmp_path / "results.json"
    np.savez(data, units=series.units, store_ids=series.store_ids, product_ids=series.product_ids,
             category_ids=series.category_ids, dates=np.array([d.toordinal() for d in series.dates]), holidays=series.holidays)
    monkeypatch.setattr(sys, "argv", ["compare.py", "--methods", "lgbm_chronos2", "--origins", str(ORIGIN),
                                      "--data", str(data), "--results", str(results)])
    compare.main()
    saved = json.loads(results.read_text())
    assert set(saved) == set(WEIGHTS)
    for name, w in WEIGHTS.items():
        expected = compare.score(series, ORIGIN, w * chronos2 + (1 - w) * lgbm)
        assert saved[name][str(ORIGIN)]["rmsse"] == pytest.approx(expected["rmsse"])
        assert saved[name][str(ORIGIN)]["rmsse_by_category"] == pytest.approx(expected["rmsse_by_category"])
        assert saved[name][str(ORIGIN)]["seconds"] >= 0
    assert calls == {"lgbm": 1, "chronos2": 1}
