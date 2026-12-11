"""予測の当たり具合の指標（docs/adr/0012-forecasting.md）。"""
import numpy as np


def rmsse(train, actual, forecast):
    """RMSSE。小さいほど当たる。

    予測の誤差の 2 乗の平均を、学習データで「前の日の値をそのまま使う」ときの誤差の 2 乗の平均で割り、平方根を取る。
    分母は、最初に売れた日より後で計算する（M5 と同じ）。分母が計算できないか 0 なら None。
    """
    train = np.asarray(train, dtype=float)
    sold = np.flatnonzero(train)
    if sold.size == 0:
        return None
    steps = np.diff(train[sold[0]:])
    if steps.size == 0 or not steps.any():
        return None
    errors = np.asarray(actual, dtype=float) - np.asarray(forecast, dtype=float)
    return float(np.sqrt(np.mean(errors**2) / np.mean(steps**2)))
