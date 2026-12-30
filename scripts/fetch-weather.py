#!/usr/bin/env python3
"""気温のファイル（backend/internal/seed/weather.csv）を、気象庁の「過去の気象データ検索」から作る（docs/adr/0062-weather.md）。

4 地域の代表の地点の、日平均気温（日ごとの値）と、日平均気温の平年値（日別。1991〜2020 年）を取る。
ページは 1 秒おきに 1 つずつ取る（地点 4 × 月 36 ＋ 地点 4 × 月 12＝192 ページ。約 4 分）。
観測が欠けた日（「×」「///」や、資料不足の「]」）は、前後の日の平均で埋め、埋めた日を表示する。
平年値の月の平均が、月の平年値（気象庁の表）と 0.15℃ 以内でそろうことを確かめる。

使い方: python3 scripts/fetch-weather.py [出力のパス]
"""
import calendar
import csv
import datetime as dt
import re
import sys
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / "backend" / "internal" / "seed" / "weather.csv"
FIRST, LAST = dt.date(2023, 12, 1), dt.date(2026, 11, 30)  # backend/internal/seed/data.go の期間
BASE = "https://www.data.jma.go.jp/stats/etrn/view/"

# 地域（backend/internal/seed/catalog.go の regions）→ 代表の地点（府県番号・地点番号）
STATIONS = {1: ("東京", 44, 47662), 2: ("大阪", 62, 47772), 3: ("名古屋", 51, 47636), 4: ("福岡", 82, 47807)}

# 月の平年値（平均気温。1991〜2020 年）。日別の平年値の確かめに使う（気象庁「平年値（年・月ごとの値）」）
MONTHLY_NORMALS = {
    1: [5.4, 6.1, 9.4, 14.3, 18.8, 21.9, 25.7, 26.9, 23.3, 18.0, 12.5, 7.7],
    2: [6.2, 6.6, 9.9, 15.2, 20.1, 23.6, 27.7, 29.0, 25.2, 19.5, 13.8, 8.7],
    3: [4.8, 5.5, 9.2, 14.6, 19.4, 23.0, 26.9, 28.2, 24.5, 18.6, 12.6, 7.2],
    4: [6.9, 7.8, 10.8, 15.4, 19.9, 23.3, 27.4, 28.4, 24.7, 19.6, 14.2, 9.1],
}

HEADER = [
    "# 出典：気象庁ホームページ（https://www.data.jma.go.jp/stats/etrn/index.php）の「日ごとの値」と「平年値（日ごとの値）」を加工して作成",
    "# 加工: 4 地域の代表の地点（関東＝東京・関西＝大阪・中部＝名古屋・九州＝福岡）の日平均気温を、地域の気温として使う。"
    "欠けた日は前後の日の平均で埋める。作り方は scripts/fetch-weather.py（docs/adr/0062-weather.md）",
    "# 観測値は 2026-11-30 まで。2026-12-01 からの気温は、この平年値に架空のずれを足した値で、気象庁の観測値ではない（docs/adr/0090-daily-synthetic-data.md）",
]


def get(url):
    request = urllib.request.Request(url, headers={"User-Agent": "storechat-weather-fetch"})
    with urllib.request.urlopen(request, timeout=60) as response:
        page = response.read().decode("utf-8")
    time.sleep(1)
    return page


def rows(page):
    """表の行（class="mtx"）ごとの、セルの文字（th と td）。見出しの行は、数字で始まらないので呼ぶ側で捨てる。"""
    out = []
    for row in re.findall(r'<tr class="mtx"[^>]*>(.*?)</tr>', page, re.S):
        cells = [re.sub(r"<[^>]+>", "", c).strip() for c in re.findall(r"<t[hd][^>]*>(.*?)</t[hd]>", row, re.S)]
        out.append(cells)
    return out


def value(text):
    """気温の文字を数にする。「)」（準正常値）はそのまま使い、欠測・資料不足は None。"""
    text = text.replace(")", "").strip()
    if not text or "]" in text or text in {"×", "///", "--", "---", "#"}:
        return None
    try:
        return float(text)
    except ValueError:
        return None


def months():
    year, month = FIRST.year, FIRST.month
    while (year, month) <= (LAST.year, LAST.month):
        yield year, month
        year, month = (year + 1, 1) if month == 12 else (year, month + 1)


def observed(prec, block):
    """日 → 日平均気温（欠けは None）。日ごとの値の表は、日・気圧 2・降水量 3・気温（平均・最高・最低）の順。"""
    days = {}
    for year, month in months():
        page = get(f"{BASE}daily_s1.php?prec_no={prec}&block_no={block}&year={year}&month={month}&day=&view=")
        found = 0
        for cells in rows(page):
            if not cells or not cells[0].isdigit():
                continue
            day = dt.date(year, month, int(cells[0]))
            days[day] = value(cells[6])
            found += 1
        if found != calendar.monthrange(year, month)[1]:
            sys.exit(f"{prec}/{block} {year}-{month}: 日の行が {found} 個（月の日数と違う）")
    return days


def normals(prec, block):
    """(月, 日) → 日平均気温の平年値。日別の平年値の表は、日（「1日」）・降水量・気温（平均・最高・最低）の順。"""
    out = {}
    for month in range(1, 13):
        page = get(f"{BASE}nml_sfc_d.php?prec_no={prec}&block_no={block}&year=&month={month}&day=&view=")
        for cells in rows(page):
            day = re.fullmatch(r"(\d+)日", cells[0]) if cells else None
            if not day:
                continue
            normal = value(cells[2])
            if normal is None:
                sys.exit(f"{prec}/{block} {month}-{cells[0]}: 平年値が読めません: {cells[:5]}")
            out[(month, int(day.group(1)))] = normal
    return out


def fill(days):
    """欠けた日を、前後の欠けていない日の平均で埋める。埋めた日を返す。"""
    dates = sorted(days)
    filled = []
    for i, day in enumerate(dates):
        if days[day] is not None:
            continue
        before = next((days[d] for d in reversed(dates[:i]) if days[d] is not None), None)
        after = next((days[d] for d in dates[i + 1:] if days[d] is not None), None)
        known = [v for v in (before, after) if v is not None]
        days[day] = round(sum(known) / len(known), 1)
        filled.append(day)
    return filled


def main():
    out = Path(sys.argv[1]) if len(sys.argv) > 1 else OUT
    lines = []
    for region, (name, prec, block) in STATIONS.items():
        normal = normals(prec, block)
        for month in range(1, 13):
            mean = sum(v for (m, _), v in normal.items() if m == month) / sum(1 for (m, _) in normal if m == month)
            if abs(mean - MONTHLY_NORMALS[region][month - 1]) > 0.15:
                sys.exit(f"{name} {month} 月: 日別の平年値の平均 {mean:.2f} が、月の平年値 {MONTHLY_NORMALS[region][month - 1]} とそろいません")
        days = observed(prec, block)
        for day in fill(days):
            print(f"{name} {day}: 観測が欠けていたので、前後の日の平均で埋めました", file=sys.stderr)
        for day in sorted(days):
            key = (day.month, day.day) if (day.month, day.day) in normal else (2, 28)  # 2/29 の平年値が無いときは 2/28
            lines.append((day.isoformat(), region, f"{days[day]:.1f}", f"{normal[key]:.1f}"))
        print(f"{name}: {len(days)} 日", file=sys.stderr)

    lines.sort()
    with out.open("w", newline="", encoding="utf-8") as f:
        for header in HEADER:
            f.write(header + "\n")
        writer = csv.writer(f, lineterminator="\n")
        writer.writerow(["day_date", "region_id", "mean_temp", "normal_temp"])
        writer.writerows(lines)
    print(f"{out}: {len(lines)} 行", file=sys.stderr)


if __name__ == "__main__":
    main()
