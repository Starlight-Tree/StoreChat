#!/usr/bin/env python3
"""品質ゲートの整合を検査する。成功は無言、失敗は詳しく（exit 1）。

検査:
  1. 対応ステップが全部 ☑ なのに、判定が ☐ の行      -> 確認が要る
  2. 品質ゲートの Phase 名・ステップ番号が、本体と合わない -> ズレ
  3. 判定が ☑ なのに、対応ステップに ☐ がある行         -> 先に通した、または差し戻し後に古いまま
  4. 判定が ☐ と ☑ 以外
使い方: check-quality-gate.py [roadmap.md のパス]
"""
import re
import sys
from pathlib import Path

DEFAULT = Path(__file__).resolve().parent.parent / "docs" / "roadmap.md"


def section(text, path, start, end=None):
    """見出し start から、見出し end の手前まで（end が無ければ末尾まで）。"""
    i = text.find(start)
    if i < 0:
        sys.exit(f"検査できません: 「{start}」の節が見つかりません（{path}）")
    j = text.find(end, i + 1) if end else len(text)
    return text[i : j if j >= 0 else len(text)]


def rows(html):
    """表の行ごとの、マスの文字（タグは除く）。"""
    return [
        [re.sub(r"<[^>]+>", "", cell).strip() for cell in re.findall(r"<td[^>]*>(.*?)</td>", row, re.S)]
        for row in re.findall(r"<tr>(.*?)</tr>", html, re.S)
    ]


def read_flow(text, path):
    """開発フロー: Phase 番号 -> 名前"""
    flow = {}
    for cells in rows(section(text, path, "## 開発フロー", "## 前提条件")):
        if len(cells) >= 2 and cells[0].isdigit():
            flow[cells[0]] = cells[1]
    return flow


def read_steps(text):
    """ステップ: "N-M" -> ☑/☐（Phase 節の中だけ）"""
    steps = {}
    for cells in rows(text[: text.find("## 品質ゲート")]):
        if cells and re.fullmatch(r"\d-\d+", cells[0]) and cells[-1] in ("☑", "☐"):
            steps[cells[0]] = cells[-1]
    return steps


def expand(spec):
    """対応ステップの欄（「1-2、2-1〜2-3」）-> ステップ番号の一覧"""
    out = []
    for part in re.split(r"[、,]", spec):
        part = part.strip()
        if "〜" in part:
            first, last = part.split("〜")
            phase_no, first_no = first.split("-")
            _, last_no = last.split("-")
            out += [f"{phase_no}-{i}" for i in range(int(first_no), int(last_no) + 1)]
        elif part:
            out.append(part)
    return out


def check_gates(text, path, flow, steps):
    """品質ゲートの表を 1 行ずつ確かめ、合わない点の一覧を返す。"""
    errors = []
    phase = None
    for cells in rows(section(text, path, "## 品質ゲート", "## 参考資料")):
        if len(cells) < 4 or not cells[0].isdigit():
            continue
        no, cond, spec, verdict = cells[0], cells[-3], cells[-2], cells[-1]
        if len(cells) >= 5:  # Phase 列がある行（rowspan の先頭）
            phase = cells[1]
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
            errors.append(
                f"No.{no}: 判定が ☑ ですが、対応ステップ {open_steps} が ☐ です。判定か、ステップのどちらかが古いです。"
            )
    return errors


def main():
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else DEFAULT
    text = path.read_text(encoding="utf-8")
    flow = read_flow(text, path)
    steps = read_steps(text)
    errors = check_gates(text, path, flow, steps)
    if errors:
        print("品質ゲートの検査に失敗しました:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
