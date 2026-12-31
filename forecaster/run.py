"""予測と当たり具合を作って、DB に入れる（docs/adr/0012-forecasting.md）。

接続先は環境変数 DATABASE_URL。データの最終日までの予測が入っていれば、何もしない（作り直すときは --force）。
過去の日の予測は、--until <日付> で作る（その日までの売上だけで学習する。docs/adr/0091-past-order-points.md）。
"""
import argparse
import datetime
import os
import sys
from dataclasses import replace

import numpy as np
import psycopg

import event
from baseline import seasonal_naive
from metrics import rmsse
from model import HORIZON, Series, forecast, upper

METHOD = "lightgbm"
METRIC = "rmsse"
KEEP_DAYS = 35  # 予測を残す日数。データの日ごとに新しい 1 回を残し、ほかは保存のときに消す（docs/adr/0091-past-order-points.md）


def load(connection):
    """DB の売上を、商品×店舗の系列にする。行事の時期だけ扱う商品は入れない（docs/adr/0079-event-order-deadline.md）。"""
    first, last = connection.execute("SELECT min(day_date), max(day_date) FROM sales_daily").fetchone()
    if first is None:
        sys.exit("売上のデータがありません")
    days = (last - first).days + 1
    dates = [first + datetime.timedelta(days=i) for i in range(days + HORIZON)]
    events = {product for (product,) in connection.execute("SELECT product_id FROM event_products")}
    pairs = [pair for pair in connection.execute(
        """SELECT s.store_id, p.product_id, p.category_id
           FROM stores s CROSS JOIN products p ORDER BY s.store_id, p.product_id""").fetchall() if pair[1] not in events]
    row_of = {(store, product): i for i, (store, product, _) in enumerate(pairs)}
    units = np.zeros((len(pairs), days), dtype=np.int32)
    with connection.cursor() as cursor:
        with cursor.copy("COPY (SELECT store_id, product_id, day_date, units FROM sales_daily) TO STDOUT") as copy:
            copy.set_types(["int2", "int4", "date", "int4"])
            for store, product, day, sold in copy.rows():
                if product not in events:
                    units[row_of[store, product], (day - first).days] = sold
    holidays = {day for (day,) in connection.execute("SELECT day_date FROM calendar_days WHERE is_holiday")}
    stores, products, categories = (np.array(column) for column in zip(*pairs))
    return Series(units=units, store_ids=stores, product_ids=products, category_ids=categories,
                  dates=dates, holidays=np.array([date in holidays for date in dates]))


def evaluate(series):
    """最後の 28 日を隠して予測し、商品ごと（全店舗の合計）の当たり具合を返す: {商品: (LightGBM, 基準)}。"""
    train_days = series.units.shape[1] - HORIZON
    past = replace(series, units=series.units[:, :train_days])
    predicted = forecast(past)
    naive = seasonal_naive(past.units, HORIZON)
    actual = series.units[:, train_days:]
    scores = {}
    for product in np.unique(series.product_ids):
        rows = series.product_ids == product
        history, sold = past.units[rows].sum(axis=0), actual[rows].sum(axis=0)
        ours = rmsse(history, sold, predicted[rows].sum(axis=0))
        theirs = rmsse(history, sold, naive[rows].sum(axis=0))
        if ours is not None and theirs is not None:
            scores[int(product)] = (ours, theirs)
    return scores


def save(connection, series, last, predicted, high, scores, events=()):
    """予測と日ごとの 95% 点 high、当たり具合を、まとめて 1 回分として入れる。途中で失敗したら、何も残らない。

    events は、行事の商品の行（event.upcoming。docs/adr/0079-event-order-deadline.md）。同じ回に入れる。"""
    with connection.transaction(), connection.cursor() as cursor:
        run_id = cursor.execute(
            "INSERT INTO forecast_runs (method, trained_until) VALUES (%s, %s) RETURNING run_id",
            (METHOD, last)).fetchone()[0]
        with cursor.copy(
                "COPY forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units) FROM STDIN") as copy:
            for row, (store, product) in enumerate(zip(series.store_ids, series.product_ids)):
                for ahead in range(HORIZON):
                    copy.write_row((run_id, int(store), int(product), last + datetime.timedelta(days=ahead + 1),
                                    f"{predicted[row, ahead]:.3f}", f"{high[row, ahead]:.3f}"))
            for store, product, day, units, upper_units in events:
                copy.write_row((run_id, store, product, day, f"{units:.3f}", f"{upper_units:.3f}"))
        cursor.executemany(
            """INSERT INTO forecast_scores (run_id, product_id, metric, score, baseline_score)
               VALUES (%s, %s, %s, %s, %s)""",
            [(run_id, product, METRIC, ours, theirs) for product, (ours, theirs) in scores.items()])
        # 並びは、API が選ぶ「最新の回」と同じ。予測と当たり具合の行は、外部キーで一緒に消える
        cursor.execute(
            """DELETE FROM forecast_runs WHERE run_id NOT IN
               (SELECT DISTINCT ON (trained_until) run_id FROM forecast_runs ORDER BY trained_until DESC, run_id DESC)
               OR trained_until <= (SELECT max(trained_until) FROM forecast_runs) - %s""", (KEEP_DAYS,))
    return run_id


def report(scores):
    """評価表（手法×指標）。"""
    ours, theirs = (np.array(column) for column in zip(*scores.values()))
    return "\n".join([
        "| 手法 | RMSSE の平均 | RMSSE の中央値 | ベースラインより当たった商品 |",
        "|---|---|---|---|",
        f"| ベースライン（7 日前の値） | {theirs.mean():.3f} | {np.median(theirs):.3f} | － |",
        f"| LightGBM | {ours.mean():.3f} | {np.median(ours):.3f} | {int((ours < theirs).sum())} / {len(ours)} |",
    ])


def main():
    parser = argparse.ArgumentParser(description="予測と日ごとの 95%% 点を作って、DB に入れる")
    parser.add_argument("--force", action="store_true", help="入っていても、作り直す")
    parser.add_argument("--until", type=datetime.date.fromisoformat, metavar="YYYY-MM-DD",
                        help="この日までの売上だけで作る（省くと、データの最後の日）")
    options = parser.parse_args(sys.argv[1:])
    url = os.environ["DATABASE_URL"]
    with psycopg.connect(url, autocommit=True) as connection:
        # 毎晩動くので、入っているかを先に見る。入っていれば、売上（約 220 万行）を読まずに終わる
        last = connection.execute("SELECT max(day_date) FROM sales_daily").fetchone()[0]
        if options.until:
            if last is None or options.until > last:
                sys.exit(f"{options.until} の売上がありません（データは {last} まで）")
            # 古い日の回は、入れても保存のときに消える（save の KEEP_DAYS）。学習する前に止める
            newest = connection.execute("SELECT max(trained_until) FROM forecast_runs").fetchone()[0]
            if newest and options.until <= newest - datetime.timedelta(days=KEEP_DAYS):
                sys.exit(f"{options.until} の予測は残りません（残すのは、最新の回 {newest} までの {KEEP_DAYS} 日分）")
            last = options.until
        done = connection.execute(
            "SELECT 1 FROM forecast_runs WHERE method = %s AND trained_until = %s", (METHOD, last)).fetchone()
        if done and not options.force:
            print(f"{last} までの予測は、入っています。")
            return
        series = load(connection)
        event_sales = event.read(connection)
    if options.until:  # その日より後の売上は、見せない
        series = replace(series, units=series.units[:, :(last - series.dates[0]).days + 1])
    # 学習の間（数十分）は、DB につながない。つないだままだと DB が眠れず、その間の費用がかかる（docs/adr/0089-forecast-after-batch.md）
    last = series.dates[series.units.shape[1] - 1]
    scores = evaluate(series)
    predicted = forecast(series)
    stores = sorted({int(store) for store in series.store_ids})
    events = event.upcoming(*event_sales, stores, last, HORIZON)
    high = upper(series, predicted)
    with psycopg.connect(url, autocommit=True) as connection:
        run_id = save(connection, series, last, predicted, high, scores, events)
    print(f"予測と日ごとの 95% 点を作りました（run_id {run_id}、{last} まで学習、{HORIZON} 日先まで）\n")
    print(report(scores))


if __name__ == "__main__":
    main()
