#!/usr/bin/env python3
"""品質ゲートの整合を検査する。成功は無言、失敗は詳しく（exit 1）。

検査:
  1. 対応ステップが全部 ☑ なのに、判定が ☐ の行      -> 確認が要る（今回の漏れ）
  2. 品質ゲートの Phase 名・ステップ番号が、本体と合わない -> ズレ（5 フェーズと 6 フェーズの取り残し）
  3. 判定が ☑ なのに、対応ステップに ☐ がある行         -> 先に通した、または差し戻し後に古いまま
  4. 判定が ☐ と ☑ 以外
使い方: check-quality-gate.py [roadmap.md のパス]
"""
import re
import sys
from pathlib import Path

DEFAULT = Path(__file__).resolve().parent.parent / "docs" / "roadmap.md"
path = Path(sys.argv[1]) if len(sys.argv) > 1 else DEFAULT
text = path.read_text(encoding="utf-8")


def section(start, end=None):
    i = text.find(start)
    if i < 0:
        sys.exit(f"検査できません: 「{start}」の節が見つかりません（{path}）")
    j = text.find(end, i + 1) if end else len(text)
    return text[i : j if j >= 0 else len(text)]


def cells(row_html):
    return [re.sub(r"<[^>]+>", "", c).strip() for c in re.findall(r"<td[^>]*>(.*?)</td>", row_html, re.S)]


# 開発フロー: Phase 番号 -> 名前
flow = {}
for r in re.findall(r"<tr>(.*?)</tr>", section("## 開発フロー", "## 前提条件"), re.S):
    c = cells(r)
    if len(c) >= 2 and c[0].isdigit():
        flow[c[0]] = c[1]

# ステップ: "N-M" -> ☑/☐（Phase 節の中だけ）
steps = {}
body = text[: text.find("## 品質ゲート")]
for r in re.findall(r"<tr>(.*?)</tr>", body, re.S):
    c = cells(r)
    if c and re.fullmatch(r"\d-\d+", c[0]) and c[-1] in ("☑", "☐"):
        steps[c[0]] = c[-1]


def expand(spec):
    out = []
    for part in re.split(r"[、,]", spec):
        part = part.strip()
        if "〜" in part:
            a, b = part.split("〜")
            pa, na = a.split("-")
            pb, nb = b.split("-")
            out += [f"{pa}-{i}" for i in range(int(na), int(nb) + 1)]
        elif part:
            out.append(part)
    return out


errors = []
phase = None
for r in re.findall(r"<tr>(.*?)</tr>", section("## 品質ゲート", "## 参考資料"), re.S):
    c = cells(r)
    if len(c) < 4 or not c[0].isdigit():
        continue
    no, cond, spec, verdict = c[0], c[-3], c[-2], c[-1]
    if len(c) >= 5:  # Phase 列がある行（rowspan の先頭）
        phase = c[1]
        m = re.fullmatch(r"Phase (\d) (.+)", phase)
        if not m or flow.get(m.group(1)) != m.group(2):
            errors.append(f"No.{no}: Phase「{phase}」が、開発フローの Phase 構成（{flow}）と合いません。")
    want = expand(spec)
    missing = [s for s in want if s not in steps]
    if missing:
        errors.append(f"No.{no}: 対応ステップ {missing} が、ロードマップにありません。")
        continue
    done = all(steps[s] == "☑" for s in want)
    if verdict not in ("☐", "☑"):
        errors.append(f"No.{no}: 判定「{verdict}」は使えません（☐ か ☑）。")
    elif done and verdict == "☐":
        errors.append(
            f"No.{no}（{phase}）「{cond}」: 対応ステップ {spec} が全部 ☑ なのに、判定が ☐ です。"
            " 合格基準を確かめて報告し、判定をユーザーに聞いてください。"
            "満たすなら判定を ☑、満たさないなら対応ステップを ☐ に戻します。"
        )
    elif verdict == "☑" and not done:
        open_steps = [s for s in want if steps[s] != "☑"]
        errors.append(f"No.{no}: 判定が ☑ ですが、対応ステップ {open_steps} が ☐ です。判定か、ステップのどちらかが古いです。")

if errors:
    print("品質ゲートの検査に失敗しました:", file=sys.stderr)
    for e in errors:
        print(f"  - {e}", file=sys.stderr)
    sys.exit(1)
