"""行事の時期だけ扱う商品の、予測の方法の比較（読み取りだけ。docs/adr/0079-event-order-deadline.md）。

行事の 1 回ごとに、その行事を扱う期間の前の日までのデータだけで予測し、実際の販売数と比べる。DB から直接読む:
  cd forecaster && DATABASE_URL=... ~/venv-forecaster/bin/python ../evals/forecast/events.py

方法: same_date＝去年の同じ日付の数 / aligned＝同じ行事を、行事までの日数でそろえる（forecaster/event.py）
     lgbm＝LightGBM に、行事の種類と行事までの日数を足す / blend＝aligned と lgbm の平均
"""
import datetime
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(os.path.dirname(HERE)), "forecaster"))

import numpy as np

import event as E

LGBM = {"objective": "tweedie", "tweedie_variance_power": 1.1, "learning_rate": 0.05, "num_leaves": 15,
        "min_data_in_leaf": 5, "seed": 20261130, "deterministic": True, "force_col_wise": True, "verbosity": -1}
LGBM_UPPER = {k: v for k, v in LGBM.items() if not k.startswith("tweedie")} | {"objective": "quantile", "alpha": 0.95}
ROUNDS = 200


def same_date(history, events, target, before):
    """去年の同じ日付の数。去年の行がない日は 0（毎年動く行事は、山の日がずれる）。95% 点は無い。"""
    last = history[-1]
    shift = (target.replace(year=events[-1].year) - events[-1]).days
    out = np.zeros(last.shape)
    for k in range(last.shape[1]):
        if 0 <= k + shift < last.shape[1]:
            out[:, k] = np.nan_to_num(last[:, k + shift])
    return out, None


def lgbm(past, product, target, stores, before, days):
    """past（行事の商品の、過去の行: 店舗・商品・行事の日・何日目か・数）から学ぶ。"""
    import lightgbm as lgb
    rows = [(r[0], r[1], r[3], (r[2] + datetime.timedelta(days=r[3] - before)).weekday()) for r in past]
    inputs, sold = np.array(rows, dtype=np.float32), np.array([r[4] for r in past], dtype=np.float32)
    ask = np.array([(s, product, k, (target + datetime.timedelta(days=k - before)).weekday())
                    for s in stores for k in range(days)], dtype=np.float32)
    out = []
    for params in (LGBM, LGBM_UPPER):
        booster = lgb.train(params, lgb.Dataset(inputs, label=sold, categorical_feature=[0, 1]), num_boost_round=ROUNDS)
        out.append(np.clip(booster.predict(ask), 0, None).reshape(len(stores), days))
    return out[0], np.maximum(out[0], out[1])


def score(actual, predicted, upper, peak):
    """wape・bias は扱う期間（行のある日だけ）、peak_* は行事の日だけ。over は、行事の日に 95% 点を超えて売れた店舗の割合。"""
    seen = ~np.isnan(actual)
    total, day = np.nansum(actual), actual[:, peak]
    return {
        "wape": float(np.abs(np.where(seen, actual - predicted, 0)).sum() / total),
        "bias": float((np.where(seen, predicted, 0).sum() - total) / total),
        "peak_wape": float(np.abs(day - predicted[:, peak]).sum() / day.sum()),
        "peak_bias": float((predicted[:, peak].sum() - day.sum()) / day.sum()),
        "over": None if upper is None else float((day > upper[:, peak]).mean()),
    }


def compare(sales, products, events, stores, last):
    """行事の 1 回ごとの、方法ごとの点数。sales は商品 → （店舗・日・数）の行、products は商品 → （行事・何日前・何日後）。"""
    results = []
    for product, (event_id, before, after) in products.items():
        days, dates = before + 1 + after, events[event_id]
        for target in dates:
            if target + datetime.timedelta(days=after) > last:
                continue
            until = target - datetime.timedelta(days=before + 1)
            history = E.occurrences(sales[product], dates, stores, before, after, until)
            if len(history) == 0:
                continue
            ended = [d for d in dates if d + datetime.timedelta(days=after) <= until][-len(history):]
            truth = E.occurrences(sales[product], [target], stores, before, after, target + datetime.timedelta(days=after))[0]
            past = []
            for other, (other_event, b, a) in products.items():
                for d in events[other_event]:
                    if d + datetime.timedelta(days=a) <= until:
                        past += [(s, other, d, (on - d).days + b, n) for s, on, n in sales[other] if 0 <= (on - d).days + b < b + 1 + a]
            found = {"same_date": same_date(history, ended, target, before), "aligned": E.aligned(history),
                     "lgbm": lgbm(past, product, target, stores, before, days)}
            found["blend"] = tuple((x + y) / 2 for x, y in zip(found["aligned"], found["lgbm"]))
            for name, (predicted, upper) in found.items():
                results.append({"product": product, "event": target.isoformat(), "past": len(history), "method": name}
                               | score(truth, predicted, upper, before))
    return results


def table(results):
    """過去の回の数ごとの、方法の平均（行事 1 回を同じ重みで平均）。"""
    lines = ["| 過去の回 | 方法 | 行事 | WAPE（期間） | WAPE（行事の日） | かたより（行事の日） | 95% 点を超えた店舗 |", "|---|---|---|---|---|---|---|"]
    for past in sorted({r["past"] for r in results}):
        for name in ("same_date", "aligned", "lgbm", "blend"):
            rows = [r for r in results if r["past"] == past and r["method"] == name]
            mean = lambda key: sum(r[key] for r in rows) / len(rows)
            over = "－" if rows[0]["over"] is None else f"{mean('over'):.1%}"
            lines.append(f"| {past} | {name} | {len(rows)} | {mean('wape'):.3f} | {mean('peak_wape'):.3f} | {mean('peak_bias'):+.1%} | {over} |")
    return "\n".join(lines)


def main():
    import psycopg
    with psycopg.connect(os.environ["DATABASE_URL"], autocommit=True) as connection:
        stores = [store for (store,) in connection.execute("SELECT store_id FROM stores ORDER BY store_id").fetchall()]
        sales, products, events = E.read(connection)
        last = connection.execute("SELECT max(day_date) FROM sales_daily").fetchone()[0]
    results = compare(sales, products, events, stores, last)
    json.dump(results, open(os.path.join(HERE, "events.json"), "w"), indent=1)
    print(table(results))


if __name__ == "__main__":
    main()
