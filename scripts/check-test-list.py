#!/usr/bin/env python3
"""テストリストと要件定義の整合を検査する。成功は無言、失敗は詳しく（exit 1）。

検査:
  1. テストの番号が、T-01 からの連番でない
  2. 題名の先頭に、機能の No. がない。要件定義にない機能・質問の番号がある
  3. 機能一覧の機能、質問カタログの質問に、テストがない（MVP の機能に、MVP のテストがない）
  4. MVP の印が、要件定義と合わない
使い方: check-test-list.py [test-list.md のパス] [requirements.md のパス]
"""
import re
import sys
from collections import defaultdict
from pathlib import Path

DOCS = Path(__file__).resolve().parent.parent / "docs"
test_path = Path(sys.argv[1]) if len(sys.argv) > 1 else DOCS / "test-list.md"
req_path = Path(sys.argv[2]) if len(sys.argv) > 2 else DOCS / "requirements.md"

# 要件定義: 機能の No.・質問の No. -> MVP か
funcs, questions = {}, {}
for row in req_path.read_text(encoding="utf-8").split("<tr>")[1:]:
    c = [x.strip() for x in re.findall(r"<td[^>]*>(.*?)</td>", row, re.S)]
    if not c:
        continue
    if re.fullmatch(r"[A-D]-\d\d", c[0]) and len(c) == 7:
        funcs[c[0]] = "✓" in c[5]
    elif re.fullmatch(r"Q-\d\d", c[0]) and len(c) == 8:
        questions[c[0]] = "✓" in c[7]

# テストリスト: (番号, 題名, MVP か)
tests = []
for line in test_path.read_text(encoding="utf-8").splitlines():
    m = re.match(r"\| (T-\d+) \| (.*?) \| (?:go test|Hurl|Playwright|evals) \| (✓?) ?\| [☐☑] \|", line)
    if m:
        tests.append((m[1], m[2], m[3] == "✓"))

if not funcs or not questions or not tests:
    sys.exit(
        f"検査できません: 機能 {len(funcs)} 件、質問 {len(questions)} 件、テスト {len(tests)} 件しか読めません。"
        "表の形を確かめてください。"
    )


def question_numbers(title):
    found = set(re.findall(r"Q-\d\d", title))
    for a, b in re.findall(r"Q-(\d\d)〜Q-(\d\d)", title):
        found |= {f"Q-{i:02d}" for i in range(int(a), int(b) + 1)}
    return found


errors = []
if [t[0] for t in tests] != [f"T-{i:02d}" for i in range(1, len(tests) + 1)]:
    errors.append("テストの番号が、T-01 からの連番になっていません。")

# No. -> その番号を確かめるテストの、MVP の印
func_tests, question_tests = defaultdict(list), defaultdict(list)
for no, title, mvp in tests:
    head = title.split(":")[0]
    fs = re.findall(r"[A-D]-\d\d", head)
    if not fs and not re.match(r"N-\d\d", head):
        errors.append(f"{no}: 題名の先頭に、機能の No. がありません。")
    for f in fs:
        func_tests[f].append(mvp)
        if f not in funcs:
            errors.append(f"{no}: {f} が、機能一覧にありません。")
        elif mvp and not funcs[f]:
            errors.append(f"{no}: MVP の印がありますが、{f} は MVP ではありません。")
    for q in sorted(question_numbers(title)):
        question_tests[q].append(mvp)
        if q not in questions:
            errors.append(f"{no}: {q} が、質問カタログにありません。")
        elif mvp != questions[q]:
            errors.append(f"{no}: MVP の印が、{q} と合いません。")

for f, is_mvp in funcs.items():
    if f not in func_tests:
        errors.append(f"{f}: テストがありません。")
    elif is_mvp and not any(func_tests[f]):
        errors.append(f"{f}: MVP の機能ですが、MVP のテストがありません。")
for q in questions:
    if q not in question_tests:
        errors.append(f"{q}: テストがありません。")

if errors:
    print("テストリストの検査に失敗しました:", file=sys.stderr)
    for e in errors:
        print(f"  - {e}", file=sys.stderr)
    sys.exit(1)
