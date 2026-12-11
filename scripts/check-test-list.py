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


def read_requirements(path):
    """要件定義: 機能の No.・質問の No. -> MVP か"""
    funcs, questions = {}, {}
    for row in path.read_text(encoding="utf-8").split("<tr>")[1:]:
        cells = [x.strip() for x in re.findall(r"<td[^>]*>(.*?)</td>", row, re.S)]
        if not cells:
            continue
        if re.fullmatch(r"[A-D]-\d\d", cells[0]) and len(cells) == 7:
            funcs[cells[0]] = "✓" in cells[5]
        elif re.fullmatch(r"Q-\d\d", cells[0]) and len(cells) == 8:
            questions[cells[0]] = "✓" in cells[7]
    return funcs, questions


def read_tests(path):
    """テストリスト: (番号, 題名, MVP か)"""
    tests = []
    for line in path.read_text(encoding="utf-8").splitlines():
        m = re.match(r"\| (T-\d+) \| (.*?) \| (?:go test|pytest|Hurl|Playwright|evals) \| (✓?) ?\| [☐☑] \|", line)
        if m:
            tests.append((m[1], m[2], m[3] == "✓"))
    return tests


def question_numbers(title):
    """題名にある質問の No.（「Q-21〜Q-24」は、間も含める）"""
    found = set(re.findall(r"Q-\d\d", title))
    for first, last in re.findall(r"Q-(\d\d)〜Q-(\d\d)", title):
        found |= {f"Q-{i:02d}" for i in range(int(first), int(last) + 1)}
    return found


def check(funcs, questions, tests):
    """テストリストを要件定義と突き合わせ、合わない点の一覧を返す。"""
    errors = []
    if [test[0] for test in tests] != [f"T-{i:02d}" for i in range(1, len(tests) + 1)]:
        errors.append("テストの番号が、T-01 からの連番になっていません。")

    # No. -> その番号を確かめるテストの、MVP の印
    func_tests, question_tests = defaultdict(list), defaultdict(list)
    for no, title, mvp in tests:
        head = title.split(":")[0]
        func_nos = re.findall(r"[A-D]-\d\d", head)
        if not func_nos and not re.match(r"N-\d\d", head):
            errors.append(f"{no}: 題名の先頭に、機能の No. がありません。")
        for func in func_nos:
            func_tests[func].append(mvp)
            if func not in funcs:
                errors.append(f"{no}: {func} が、機能一覧にありません。")
            elif mvp and not funcs[func]:
                errors.append(f"{no}: MVP の印がありますが、{func} は MVP ではありません。")
        for question in sorted(question_numbers(title)):
            question_tests[question].append(mvp)
            if question not in questions:
                errors.append(f"{no}: {question} が、質問カタログにありません。")
            elif mvp != questions[question]:
                errors.append(f"{no}: MVP の印が、{question} と合いません。")

    for func, is_mvp in funcs.items():
        if func not in func_tests:
            errors.append(f"{func}: テストがありません。")
        elif is_mvp and not any(func_tests[func]):
            errors.append(f"{func}: MVP の機能ですが、MVP のテストがありません。")
    for question in questions:
        if question not in question_tests:
            errors.append(f"{question}: テストがありません。")
    return errors


def main():
    test_path = Path(sys.argv[1]) if len(sys.argv) > 1 else DOCS / "test-list.md"
    req_path = Path(sys.argv[2]) if len(sys.argv) > 2 else DOCS / "requirements.md"
    funcs, questions = read_requirements(req_path)
    tests = read_tests(test_path)
    if not funcs or not questions or not tests:
        sys.exit(
            f"検査できません: 機能 {len(funcs)} 件、質問 {len(questions)} 件、テスト {len(tests)} 件しか読めません。"
            "表の形を確かめてください。"
        )
    errors = check(funcs, questions, tests)
    if errors:
        print("テストリストの検査に失敗しました:", file=sys.stderr)
        for e in errors:
            print(f"  - {e}", file=sys.stderr)
        sys.exit(1)


if __name__ == "__main__":
    main()
