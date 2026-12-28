"""行事の時期だけ扱う商品の予測（docs/adr/0079-event-order-deadline.md）。

今の LightGBM（model.py）は 28 日以上前の販売数から学ぶので、時期だけ扱う商品では 0 しか見えない。
ここでは、去年までの同じ行事を、行事の日を 0 とした日数でそろえて使う。
"""
import datetime

import numpy as np

SPREAD_OF_95 = 1.645  # 正規分布の 95% 点が、平均から何倍のばらつき離れているか
ROUNDS = 10  # 店舗の大きさと日ごとの形を、交互に求める回数


def occurrences(sales, events, stores, before, after, until):
    """sales（店舗・日・数の行）を、回×店舗×扱う期間の日（行事の日の before 日前から after 日後まで）に並べる。

    行のない日（扱っていない日）は NaN。until までに終わっていない回と、行が 1 つも無い回は入れない。"""
    row_of = {store: i for i, store in enumerate(stores)}
    ended = [event for event in events if event + datetime.timedelta(days=after) <= until]
    table = np.full((len(ended), len(stores), before + 1 + after), np.nan)
    for store, day, units in sales:
        for i, event in enumerate(ended):
            offset = (day - event).days + before
            if 0 <= offset < table.shape[2]:
                table[i, row_of[store], offset] = units
    return table[~np.isnan(table).all(axis=(1, 2))]


def aligned(history):
    """過去の回 history（回×店舗×日）から、次の回の予測と 95% 点を、店舗×日で返す。過去の回が無ければ None。

    予測 ＝ 全店舗・全部の回の、日ごとの平均 × 店舗の大きさ。95% 点は、過去の回が予測からどれだけばらついたか
    （ばらつきの 2 乗が、予測に比例するとみる）から出す。"""
    if len(history) == 0:
        return None
    seen = ~np.isnan(history)
    sold = np.nan_to_num(history)
    # 店舗の大きさと日ごとの形を、交互に求める（行のない日があると、1 回の平均では、行のある店舗に寄る）
    size = np.ones(history.shape[1])
    for _ in range(ROUNDS):
        shape = _ratio(sold.sum(axis=(0, 1)), (seen * size[:, None]).sum(axis=(0, 1)), 0.0)
        size = _ratio(sold.sum(axis=(0, 2)), (seen * shape).sum(axis=(0, 2)), 1.0)
    predicted = size[:, None] * shape
    errors = np.where(seen, (sold - predicted) ** 2 / np.maximum(predicted, 0.5), 0.0)
    # 予測も同じ回から作っているので、その分（回が n なら n/(n-1)。1 回だけなら 2 倍）を足す
    rounds = len(history)
    spread = errors.sum() / max(seen.sum(), 1) * (rounds / (rounds - 1) if rounds > 1 else 2)
    return predicted, predicted + SPREAD_OF_95 * np.sqrt(spread * predicted)


def upcoming(sales, products, events, stores, last, horizon):
    """最後の日 last の先 horizon 日に、扱う期間が入る行事の商品の予測を、（店舗・商品・日・予測・95% 点）の行で返す。

    sales は商品 → （店舗・日・数）の行、products は商品 → （行事・何日前から・何日後まで）、events は行事 → 行事の日。
    期間の外の日は 0 で埋める（読む側が、日の並びをほかの商品と同じに扱えるように）。過去の回が無い商品は出さない。"""
    rows = []
    for product, (event_id, before, after) in products.items():
        table = np.zeros((2, len(stores), horizon))
        found = False
        for event in events[event_id]:
            first = (event - last).days - before - 1  # 扱う期間の最初の日が、先の何日目か（0 から）
            if first >= horizon or first + before + after < 0:
                continue
            made = aligned(occurrences(sales[product], events[event_id], stores, before, after, last))
            if made is None:
                continue
            found = True
            for k in range(before + 1 + after):
                if 0 <= first + k < horizon:
                    table[0, :, first + k], table[1, :, first + k] = made[0][:, k], made[1][:, k]
        if found:
            rows += [(store, product, last + datetime.timedelta(days=day + 1), table[0, i, day], table[1, i, day])
                     for i, store in enumerate(stores) for day in range(horizon)]
    return rows


def read(connection):
    """DB から、upcoming と比較（evals/forecast/events.py）が使う形で読む: (売上, 行事の商品, 行事の日)。"""
    products = {product: (event_id, before, after) for product, event_id, before, after in connection.execute(
        "SELECT product_id, event_id, sells_before, sells_after FROM event_products ORDER BY product_id").fetchall()}
    events = {}
    for event_id, day in connection.execute("SELECT event_id, event_date FROM event_dates ORDER BY event_id, event_date").fetchall():
        events.setdefault(event_id, []).append(day)
    sales = {product: [] for product in products}
    for product, store, day, units in connection.execute(
            """SELECT product_id, store_id, day_date, units FROM sales_daily
               WHERE product_id IN (SELECT product_id FROM event_products) ORDER BY product_id, day_date, store_id""").fetchall():
        sales[product].append((store, day, units))
    return sales, products, events


def _ratio(top, bottom, empty):
    """top ÷ bottom。bottom が 0 の所は empty。"""
    return np.where(bottom > 0, top / np.where(bottom > 0, bottom, 1), empty)
