"""発注点のカバー率（読み取りだけ・本番に触れない。docs/adr/0053-reorder-point.md・0064-reorder-quantile.md）。
ADR-0053 の発注点（次の入庫の前の日までの予測の合計 ＋ 1.65 × 直近 56 日の販売数の標準偏差 × √日数）は、95% の欠品を防ぐ目安。
起点ごとに、その前の日を「今日」として、ADR-0053 の式で発注点を出し、
次の入庫の前の日までの販売数が、発注点以下に収まった組の割合を数える。予測は compare.py の lgbm（本番と同じ LightGBM）。

欠品した組は、売上が在庫で頭打ちになり、本当の需要が見えない。そこで、販売数が発注点以下でも、その間に在庫が 0 になった組は
「分からない」とし、カバー率を、外れに数えた下限と、当たりに数えた上限の 2 つで出す。

発注点の出し方の候補も、同じ組で比べる（結果の candidates）。
  formula: 今の式／daily_q95: 日ごとの 95% 点の合計／window_q95: 次の入庫の前の日までの合計の 95% 点
  formula_matched・window_q95_matched: 発注点の平均を daily_q95 と同じにそろえたもの（同じ在庫の量での比べ）

「次に発注できる入庫まで」の窓（ロードマップ 5-33。入荷までの日数を持つ形）でも、候補を比べる（結果の lead_window）。
  daily_q95: 日ごとの 95% 点の合計／rss: 予測の合計 ＋ 日ごとの余裕の二乗和の平方根（古典の足し方）
  cqr: 合計の 95% 点 ＋ 学習に使わない期間で測った外れ幅（Conformalized Quantile Regression）
  paths: 予測の合計 ＋ 学習に使わない期間の、予測の外れの続いた並びの上から 5%（日をまたぐ外れのそろいを残す）
  cqr_all・paths_all: 外れに、欠品で頭打ちの窓・日も入れたもの（除くと、よく売れた窓が抜けて外れ幅が小さく出る。入れると、頭打ちの販売数は本当の需要以下なので、やはり小さめ）

評価用の venv で: python evals/forecast/coverage.py [--origins 731,1068] [--data data.npz] [--results coverage.json]
データ（npz）は export.py が作る（在庫 stock_end・入庫の曜日 delivery_days・入荷までの日数 lead_days を含む）。
"""
import argparse
import json
import os
import sys
from collections import defaultdict
from dataclasses import replace

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import lightgbm as lgb
import numpy as np

import compare

M = compare.M
SERVICE_FACTOR = 1.65  # サービス水準 95%（ADR-0053 の係数）
SPREAD_DAYS = 56  # ばらつきを見る直近の日数（ADR-0053）
ALPHA = 0.95  # 発注点が目指す割合（係数 1.65 と同じ 95%）
# 95% 点の LightGBM。今の予測（forecaster/model.py）と同じ設定で、目的だけを分位点回帰にする
QUANTILE = {k: v for k, v in M.PARAMS.items() if not k.startswith("tweedie")} | {"objective": "quantile", "alpha": ALPHA}
# 入荷までの日数（カテゴリ → 日。ないカテゴリは 1 日）。乳製品（センター経由の日配品）は、納品日の 2 日前に発注する（アルビスの資料。5-33）
LEAD_DAYS = {2: 2}
CALIBRATION_DAYS = 28  # cqr・paths で外れを測る期間（起点の前の 28 日）。この期間は、外れを測るモデルの学習に使わない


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


def daily_quantile(past):
    """日ごとの 95% 点（系列 × 28 日）。今の予測と同じ入力・学習の日・木の数で学ぶ。"""
    days = past.units.shape[1]
    targets = np.arange(max(M.FIRST_TARGET, days - M.TRAIN_DAYS), days)
    sold = past.units[:, targets].T.reshape(-1)
    dataset = lgb.Dataset(M.features(past, targets), label=sold, categorical_feature=M.CATEGORICAL)
    booster = lgb.train(QUANTILE, dataset, num_boost_round=M.ROUNDS)
    predicted = booster.predict(M.features(past, np.arange(days, days + M.HORIZON)))
    return np.clip(predicted, 0, None).reshape(M.HORIZON, -1).T


def sum_daily_quantile(daily, predicted, gaps):
    """候補「日ごとの 95% 点の合計」の発注点と、予測の値を使った日の数。
    日ごとの 95% 点 daily を、先頭から gaps − 1 日分足す。95% 点がその日の予測 predicted より小さい日は、予測の値を使う。"""
    days = gaps - 1
    lifted = np.maximum(daily, predicted)
    points = np.array([lifted[i, :d].sum() for i, d in enumerate(days)])
    return points, int(sum((daily[i, :d] < predicted[i, :d]).sum() for i, d in enumerate(days)))


def window_training(past, delivery_days, window_of=None):
    """候補「合計の 95% 点」の学習の入力と的。過去の各日を窓の始まり（その前の日が「今日」）にして、
    次の入庫の前の日までの販売数の合計を的にする。入力は、今の予測の入力に、足す日数を加えたもの。
    次の入庫が翌日の組と、合計が学習の日からはみ出す組は入れない。
    window_of（「今日」の曜日 → 系列ごとの足す日数）を渡すと、窓の決め方をそれに替える。"""
    count, days = past.units.shape
    firsts = np.arange(max(M.FIRST_TARGET, days - M.TRAIN_DAYS), days)
    inputs = M.features(past, firsts).reshape(len(firsts), count, -1)  # 日 × 系列の順
    total = np.concatenate([np.zeros((count, 1)), np.cumsum(past.units, axis=1)], axis=1)
    blocks, sums = [], []
    for k, first in enumerate(firsts):
        weekday = past.dates[first - 1].isoweekday()
        lead = window_of(weekday) if window_of else days_to_next_delivery(weekday, delivery_days) - 1
        rows = np.flatnonzero((lead >= 1) & (first + lead <= days))
        blocks.append(np.column_stack([inputs[k][rows], lead[rows]]))
        sums.append(total[rows, first + lead[rows]] - total[rows, first])
    return np.concatenate(blocks).astype(np.float32), np.concatenate(sums)


def window_quantile(past, delivery_days):
    """「今日」（past の最後の日）の翌日から、次の入庫の前の日までの合計の 95% 点（系列ごと）。"""
    days = past.units.shape[1]
    inputs, sums = window_training(past, delivery_days)
    booster = lgb.train(QUANTILE, lgb.Dataset(inputs, label=sums, categorical_feature=M.CATEGORICAL), num_boost_round=M.ROUNDS)
    lead = days_to_next_delivery(past.dates[days - 1].isoweekday(), delivery_days) - 1
    return np.clip(booster.predict(np.column_stack([M.features(past, [days]), lead]).astype(np.float32)), 0, None)


def lead_days(category_ids):
    """系列ごとの、入荷までの日数（LEAD_DAYS。ないカテゴリは 1 日）。入荷までの日数の無い古いデータ用。"""
    return np.array([LEAD_DAYS.get(int(category), 1) for category in category_ids])


def series_leads(data, category_ids):
    """系列ごとの、入荷までの日数。データ（export.py が lead_times から作る）にあればそれを、無ければ lead_days（docs/adr/0066-order-lead-time.md）。"""
    if "lead_days" in data:
        return np.asarray(data["lead_days"])
    return lead_days(category_ids)


def days_to_orderable_delivery(weekday, delivery_days, leads):
    """weekday（1 が月曜）の翌日から数えて、次に発注できる入庫までの日数。今日 ＋ 入荷までの日数 leads より後の、最初の入庫の曜日まで。"""
    gaps = np.full(len(delivery_days), 14)
    for ahead in range(14, 0, -1):
        gaps = np.where(delivery_days[:, (weekday - 1 + ahead) % 7] & (ahead > leads), ahead, gaps)
    return gaps


def root_sum_square(daily, predicted, gaps):
    """候補「二乗和」。先頭から gaps − 1 日分の、予測の合計 ＋ √（日ごとの余裕〔95% 点 − 予測。負なら 0〕の二乗の合計）。
    日ごとのぶれが独立なら、合計のぶれは二乗和の平方根になる（教科書の足し方）。"""
    days = gaps - 1
    margin = np.maximum(daily, predicted) - predicted
    return np.array([predicted[i, :d].sum() + np.sqrt((margin[i, :d] ** 2).sum()) for i, d in enumerate(days)])


def scale(expected):
    """外れを割る大きさ。√予測の合計（1 未満は 1）。売れる数の多い商品ほど、外れも大きいので。"""
    return np.sqrt(np.maximum(expected, 1.0))


def upper_tail(scores):
    """外れの上から 5% の値。件数 n なら、小さいほうから ⌈(n ＋ 1) × 0.95⌉ 番目（n を超えたら最大）。測れないときは 0。"""
    count = len(scores)
    if count == 0:
        return 0.0
    rank = int(np.ceil(round((count + 1) * ALPHA, 9)))
    return float(np.sort(scores)[min(rank, count) - 1])


def window_scores(sold, points, expected, censored):
    """cqr の外れ。（販売数 − 合計の 95% 点）÷ √予測の合計。欠品で頭打ちの窓は、本当の需要が見えないので除く。"""
    keep = ~censored
    return (sold[keep] - points[keep]) / scale(expected[keep])


def shifted(base, expected, shift):
    """起点の発注点。元の値 base ＋ 外れ幅 shift × √予測の合計。"""
    return base + shift * scale(expected)


def block_scores(residuals, expected, censored, length):
    """paths の外れ。日ごとの外れ residuals を length 日続けて足し、√予測の合計 で割った値の並び。欠品の日を含む並びは除く。"""
    found = []
    for first in range(len(residuals) - length + 1):
        block = slice(first, first + length)
        if censored[block].any():
            continue
        found.append(float(residuals[block].sum() / scale(expected[block].sum())))
    return found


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


def by_category(category_ids, keep, measure):
    """カテゴリごとの結果。measure は、組の真偽を受けて結果を返す。組のないカテゴリは出さない。"""
    found = {}
    for category_id, name in compare.CATEGORIES.items():
        rows = keep & (category_ids == category_id)
        if rows.any():
            found[name] = measure(rows)
    return found


def coverage(series, stock_end, delivery_days, origin, predicted, daily=None, window=None):
    """起点 origin の前の日を「今日」にした、カバー率（全体とカテゴリごと）。次の入庫が翌日の組は除く（アプリと同じ）。
    日ごとの 95% 点 daily と、合計の 95% 点 window を渡すと、候補ごとの結果（candidates）も出す。"""
    today = origin - 1
    gaps = days_to_next_delivery(series.dates[today].isoweekday(), delivery_days)
    keep = gaps > 1
    points = reorder_points(series.units[:, :origin], predicted, gaps)
    sold = np.array([series.units[i, origin:origin + g - 1].sum() for i, g in enumerate(gaps)])
    # 今日の終わりから、次の入庫の前の日の終わりまでに、在庫が 0 の日があれば、売上は頭打ちかもしれない
    censored = np.array([(stock_end[i, today:origin + g - 1] == 0).any() for i, g in enumerate(gaps)])
    result = judge(sold[keep], points[keep], censored[keep])
    result["by_category"] = by_category(series.category_ids, keep, lambda rows: judge(sold[rows], points[rows], censored[rows]))
    if daily is None:
        return result

    expected = np.array([predicted[i, :g - 1].sum() for i, g in enumerate(gaps)])  # 売れる見込み
    summed, lifted = sum_daily_quantile(daily, predicted, gaps)
    target = summed[keep].mean()
    candidates = {"formula": points, "daily_q95": summed, "window_q95": window,
                  "formula_matched": stretch_safety(points, expected, target, keep),
                  "window_q95_matched": stretch_points(window, target, keep)}
    result["candidates"] = {}
    for name, candidate in candidates.items():
        def measure(rows, candidate=candidate):
            return judge(sold[rows], candidate[rows], censored[rows]) | {"pinball": pinball(sold[rows], candidate[rows])}
        found = measure(keep) | {"mean_point": float(candidate[keep].mean()), "mean_safety": float((candidate - expected)[keep].mean())}
        found["by_category"] = by_category(series.category_ids, keep, measure)
        result["candidates"][name] = found
    result["lifted_days"] = lifted  # 95% 点が予測より小さく、予測の値を使った日の数
    result["window_days"] = int((gaps - 1)[keep].sum())  # 足した日の数（全部の組）
    return result


def lead_coverage(series, stock_end, delivery_days, origin, predicted, daily, cqr, paths, extra=None, leads=None):
    """「次に発注できる入庫まで」の窓での、候補ごとのカバー率（5-33）。次の入庫が翌日の組も入れる（発注済みの入庫の先まで見る）。
    cqr・paths は、起点の発注点（calibrated が作る）。extra（名前 → 発注点）は、候補の後ろに足す。
    leads は系列ごとの入荷までの日数（series_leads。省くとカテゴリの決め打ち）。"""
    today = origin - 1
    leads = lead_days(series.category_ids) if leads is None else leads
    gaps = days_to_orderable_delivery(series.dates[today].isoweekday(), delivery_days, leads)
    sold = np.array([series.units[i, origin:origin + g - 1].sum() for i, g in enumerate(gaps)])
    censored = np.array([(stock_end[i, today:origin + g - 1] == 0).any() for i, g in enumerate(gaps)])
    keep = np.ones(len(gaps), dtype=bool)
    summed, _ = sum_daily_quantile(daily, predicted, gaps)
    candidates = {"daily_q95": summed, "rss": root_sum_square(daily, predicted, gaps), "cqr": cqr, "paths": paths} | (extra or {})
    result = {"window_days": int((gaps - 1).sum()), "candidates": {}}
    for name, candidate in candidates.items():
        def measure(rows, candidate=candidate):
            return judge(sold[rows], candidate[rows], censored[rows]) | {"pinball": pinball(sold[rows], candidate[rows])}
        found = measure(keep) | {"mean_point": float(candidate.mean())}
        found["by_category"] = by_category(series.category_ids, keep, measure)
        result["candidates"][name] = found
    return result


def calibrated(series, stock_end, delivery_days, origin, predicted, leads=None):
    """cqr・paths と、頭打ちも入れた cqr_all・paths_all の、起点の発注点（名前 → 系列ごと。「次に発注できる入庫まで」の窓）。
    起点の CALIBRATION_DAYS 日前までで学び、その後の CALIBRATION_DAYS 日（起点の前の日まで）で外れを測る（学習と測る期間を分ける）。
    外れ幅は、cqr はカテゴリごと、paths はカテゴリと窓の日数ごとに、上から 5% の値を取る。"""
    start = origin - CALIBRATION_DAYS
    fit = replace(series, units=series.units[:, :start])
    past = replace(series, units=series.units[:, :origin])
    leads = lead_days(series.category_ids) if leads is None else leads

    def window_of(weekday):
        return days_to_orderable_delivery(weekday, delivery_days, leads) - 1

    windows = window_of(series.dates[origin - 1].isoweekday())
    expected = np.array([predicted[i, :w].sum() for i, w in enumerate(windows)])
    categories = series.category_ids

    # paths: 起点の 28 日前までで学んだ予測と、その後の 28 日の販売数の差を、窓の日数だけ続けて足す
    backtest = compare.METHODS["lgbm"](fit)  # 系列 × 28 日（start 〜 origin − 1）
    residuals = series.units[:, start:origin] - backtest
    stocked_out = stock_end[:, start:origin] == 0
    pairs = list(zip(categories.tolist(), windows.tolist()))
    found = {}
    for name, skipped in (("paths", stocked_out), ("paths_all", np.zeros_like(stocked_out))):
        path_shift = {}
        for category, window in set(pairs):
            rows = np.flatnonzero((categories == category) & (windows == window))
            scores = [score for i in rows for score in block_scores(residuals[i], backtest[i], skipped[i], window)]
            path_shift[(category, window)] = upper_tail(np.array(scores))
        found[name] = shifted(expected, expected, np.array([path_shift[pair] for pair in pairs]))

    # cqr: 合計の 95% 点を起点の 28 日前までで学び、その後の窓（起点の前の日までに収まるもの）の外れを測る
    inputs, sums = window_training(fit, delivery_days, window_of)
    booster = lgb.train(QUANTILE, lgb.Dataset(inputs, label=sums, categorical_feature=M.CATEGORICAL), num_boost_round=M.ROUNDS)
    scores, scores_all = defaultdict(list), defaultdict(list)
    for today in range(start - 1, origin - 1):
        lengths = window_of(series.dates[today].isoweekday())
        rows = np.flatnonzero(today + lengths <= origin - 1)
        if len(rows) == 0:
            continue
        inputs = np.column_stack([M.features(past, [today + 1])[rows], lengths[rows]]).astype(np.float32)
        points = np.clip(booster.predict(inputs), 0, None)
        first = today + 1
        sold = np.array([series.units[i, first:first + lengths[i]].sum() for i in rows])
        planned = np.array([backtest[i, first - start:first - start + lengths[i]].sum() for i in rows])
        censored = np.array([(stock_end[i, today:first + lengths[i]] == 0).any() for i in rows])
        for category, score in zip(categories[rows][~censored], window_scores(sold, points, planned, censored)):
            scores[int(category)].append(score)
        for category, score in zip(categories[rows], window_scores(sold, points, planned, np.zeros_like(censored))):
            scores_all[int(category)].append(score)
    inputs = np.column_stack([M.features(past, [origin]), windows]).astype(np.float32)
    window_points = np.clip(booster.predict(inputs), 0, None)
    for name, collected in (("cqr", scores), ("cqr_all", scores_all)):
        found[name] = shifted(window_points, expected, np.array([upper_tail(np.array(collected[int(c)])) for c in categories]))
    return found


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--origins", default=",".join(map(str, compare.ORIGINS)))
    parser.add_argument("--data", default="data.npz")
    parser.add_argument("--results", default="coverage.json")
    args = parser.parse_args()

    series = compare.load(args.data)
    z = np.load(os.path.join(HERE, args.data))
    results = {}
    leads = series_leads(z, series.category_ids)
    for origin in [int(o) for o in args.origins.split(",")]:
        past = replace(series, units=series.units[:, :origin])
        predicted = compare.METHODS["lgbm"](past)
        daily = daily_quantile(past)
        results[str(origin)] = coverage(series, z["stock_end"], z["delivery_days"], origin, predicted,
                                        daily, window_quantile(past, z["delivery_days"]))
        points = calibrated(series, z["stock_end"], z["delivery_days"], origin, predicted, leads)
        results[str(origin)]["lead_window"] = lead_coverage(
            series, z["stock_end"], z["delivery_days"], origin, predicted, daily, points["cqr"], points["paths"],
            extra={"cqr_all": points["cqr_all"], "paths_all": points["paths_all"]}, leads=leads)
        found = results[str(origin)]
        print(f"origin={origin} ({series.dates[origin]}) 組 {found['count']}・カバー率 "
              f"{found['coverage_low']:.3f}〜{found['coverage_high']:.3f}（分からない {found['unknown']}）", flush=True)
        for name, candidate in found["candidates"].items():
            print(f"  {name}: {candidate['coverage_low']:.3f}〜{candidate['coverage_high']:.3f}・外れ {candidate['miss']}"
                  f"・損失 {candidate['pinball']:.3f}・発注点の平均 {candidate['mean_point']:.2f}", flush=True)
        print(f"  予測の値を使った日 {found['lifted_days']} / {found['window_days']}", flush=True)
        for name, candidate in found["lead_window"]["candidates"].items():
            print(f"  次に発注できる入庫まで・{name}: {candidate['coverage_low']:.3f}〜{candidate['coverage_high']:.3f}"
                  f"・外れ {candidate['miss']}・損失 {candidate['pinball']:.3f}・発注点の平均 {candidate['mean_point']:.2f}", flush=True)
        json.dump(results, open(os.path.join(HERE, args.results), "w"), ensure_ascii=False, indent=1)


if __name__ == "__main__":
    main()
