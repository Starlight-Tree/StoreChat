"""発注点のカバー率（読み取りだけ・本番に触れない。docs/adr/0053-reorder-point.md）。
発注点（次の入庫の前の日までの予測の合計 ＋ 1.65 × 直近 56 日の販売数の標準偏差 × √日数）は、95% の欠品を防ぐ目安。
起点ごとに、その前の日を「今日」として、アプリ（backend/internal/analytics/reorder.go）と同じ式で発注点を出し、
次の入庫の前の日までの販売数が、発注点以下に収まった組の割合を数える。予測は compare.py の lgbm（本番と同じ LightGBM）。

欠品した組は、売上が在庫で頭打ちになり、本当の需要が見えない。そこで、販売数が発注点以下でも、その間に在庫が 0 になった組は
「分からない」とし、カバー率を、外れに数えた下限と、当たりに数えた上限の 2 つで出す。

評価用の venv で: python evals/forecast/coverage.py [--origins 731,1068] [--data data.npz] [--results coverage.json]
データ（npz）は export.py が作る（在庫 stock_end と入庫の曜日 delivery_days を含む）。
"""
import argparse
import json
import os
import sys
from dataclasses import replace

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import numpy as np

import compare

SERVICE_FACTOR = 1.65  # サービス水準 95%（analytics.ServiceFactor）
SPREAD_DAYS = 56  # ばらつきを見る直近の日数（analytics.SpreadDays）
ALPHA = 0.95  # 発注点が目指す割合（係数 1.65 と同じ 95%）


def days_to_next_delivery(weekday, delivery_days):
    """weekday（1 が月曜）の翌日から数えて、次の入庫までの日数（1〜7）。delivery_days は 系列 × 7 曜日（月〜日）の真偽。"""
    gaps = np.full(len(delivery_days), 7)
    for ahead in range(7, 0, -1):
        gaps = np.where(delivery_days[:, (weekday - 1 + ahead) % 7], ahead, gaps)
    return gaps


def reorder_points(past_units, predicted, gaps):
    """系列ごとの発注点。予測の先頭から gaps − 1 日分の合計 ＋ 1.65 × 直近 56 日の標本標準偏差 × √(gaps − 1)。"""
    days = gaps - 1
    expected = np.array([predicted[i, :d].sum() for i, d in enumerate(days)])
    spread = past_units[:, -SPREAD_DAYS:].astype(float).std(axis=1, ddof=1)
    return expected + SERVICE_FACTOR * spread * np.sqrt(days)


def sum_daily_quantile(daily, predicted, gaps):
    """候補「日ごとの 95% 点の合計」の発注点と、予測の値を使った日の数。
    日ごとの 95% 点 daily を、先頭から gaps − 1 日分足す。95% 点がその日の予測 predicted より小さい日は、予測の値を使う。"""
    days = gaps - 1
    lifted = np.maximum(daily, predicted)
    points = np.array([lifted[i, :d].sum() for i, d in enumerate(days)])
    return points, int(sum((daily[i, :d] < predicted[i, :d]).sum() for i, d in enumerate(days)))


def pinball(sold, points):
    """分位点の損失（α＝0.95）。販売数が発注点より多い分に 0.95、少ない分に 0.05 を掛けた平均。
    欠品で頭打ちの販売数に対して測るので、低い発注点が得をする。これだけでは選ばない。"""
    over = sold - points
    return float(np.mean(np.maximum(ALPHA * over, (ALPHA - 1) * over)))


def stretch_safety(points, expected, target, keep):
    """「同じ在庫の量」にそろえた、今の式の発注点。安全在庫（発注点 − 売れる見込み expected）に倍率を掛け、
    keep の組の発注点の平均を target にする。安全在庫がないときは、そのまま返す。"""
    safety = points[keep].mean() - expected[keep].mean()
    if safety == 0:
        return points
    return expected + (target - expected[keep].mean()) / safety * (points - expected)


def stretch_points(points, target, keep):
    """「同じ在庫の量」にそろえた、合計の 95% 点。発注点に倍率を掛け、keep の組の平均を target にする。"""
    return points * target / points[keep].mean()


def judge(sold, points, censored):
    """当たり（発注点以下で、欠品なし）・外れ（発注点を超えた）・分からない（発注点以下だが、欠品で頭打ち）の数と、カバー率の下限・上限。"""
    hit = int(np.sum((sold <= points) & ~censored))
    miss = int(np.sum(sold > points))
    unknown = int(np.sum((sold <= points) & censored))
    count = hit + miss + unknown
    return {"count": count, "hit": hit, "miss": miss, "unknown": unknown,
            "coverage_low": hit / count if count else None, "coverage_high": (hit + unknown) / count if count else None}


def coverage(series, stock_end, delivery_days, origin, predicted):
    """起点 origin の前の日を「今日」にした、カバー率（全体とカテゴリごと）。次の入庫が翌日の組は除く（アプリと同じ）。"""
    today = origin - 1
    gaps = days_to_next_delivery(series.dates[today].isoweekday(), delivery_days)
    keep = gaps > 1
    points = reorder_points(series.units[:, :origin], predicted, gaps)
    sold = np.array([series.units[i, origin:origin + g - 1].sum() for i, g in enumerate(gaps)])
    # 今日の終わりから、次の入庫の前の日の終わりまでに、在庫が 0 の日があれば、売上は頭打ちかもしれない
    censored = np.array([(stock_end[i, today:origin + g - 1] == 0).any() for i, g in enumerate(gaps)])
    result = judge(sold[keep], points[keep], censored[keep])
    result["by_category"] = {}
    for category_id, name in compare.CATEGORIES.items():
        rows = keep & (series.category_ids == category_id)
        if rows.any():
            result["by_category"][name] = judge(sold[rows], points[rows], censored[rows])
    return result


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--origins", default=",".join(map(str, compare.ORIGINS)))
    parser.add_argument("--data", default="data.npz")
    parser.add_argument("--results", default="coverage.json")
    args = parser.parse_args()

    series = compare.load(args.data)
    z = np.load(os.path.join(HERE, args.data))
    results = {}
    for origin in [int(o) for o in args.origins.split(",")]:
        predicted = compare.METHODS["lgbm"](replace(series, units=series.units[:, :origin]))
        results[str(origin)] = coverage(series, z["stock_end"], z["delivery_days"], origin, predicted)
        found = results[str(origin)]
        print(f"origin={origin} ({series.dates[origin]}) 組 {found['count']}・カバー率 "
              f"{found['coverage_low']:.3f}〜{found['coverage_high']:.3f}（分からない {found['unknown']}）", flush=True)
        json.dump(results, open(os.path.join(HERE, args.results), "w"), ensure_ascii=False, indent=1)


if __name__ == "__main__":
    main()
