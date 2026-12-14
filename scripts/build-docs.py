#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API 仕様は、Redoc の 1 ページで見せる。元の docs/ は変えない。
「コードの順路」のページは、.tours/ の順路の説明と、実際のファイルから抜き出したコードで作る。
メニューは、README.ja.md の「ドキュメント」の節の、分類（### の見出し）ごとの表から作る。
文書を足すときは、当てはまる分類の表に足す。
サイトの最初のページは、docs/walkthrough.md。
色とロゴは、アプリにそろえる（scripts/docs-site.css、frontend/app/icon.svg）。
zensical が要る。
"""
import json
import os
import re
import shutil
import subprocess
import textwrap
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
HOME = DOCS / "walkthrough.md"  # サイトの最初のページにする文書
TOUR = ROOT / ".tours" / "chat-question.tour"
TOUR_PAGE = "code-tour.md"
TOUR_NAME = "コードの順路"
STYLE = ROOT / "scripts" / "docs-site.css"
ICON = ROOT / "frontend" / "app" / "icon.svg"
WORK = ROOT / ".site-build"
REPO = "https://github.com/Starlight-Tree/StoreChat"
SITE = "https://starlight-tree.github.io/StoreChat/"
APP = "https://storechat-web-6mle2qyxsa-an.a.run.app"

CONFIG = """[project]
site_name = "StoreChat の文書"
site_url = "{site}"
repo_url = "{repo}"
docs_dir = "docs"
site_dir = "site"
nav = {nav}
extra_css = ["assets/site.css"]

[project.theme]
language = "ja"
logo = "assets/icon.svg"
favicon = "assets/icon.svg"

# 配色は、システムの設定に合わせる。ヘッダーのボタンで、ライト・ダークに切り替えられる
[[project.theme.palette]]
media = "(prefers-color-scheme)"
toggle.icon = "lucide/sun-moon"
toggle.name = "ライトモードにする"

[[project.theme.palette]]
media = "(prefers-color-scheme: light)"
scheme = "default"
toggle.icon = "lucide/sun"
toggle.name = "ダークモードにする"

[[project.theme.palette]]
media = "(prefers-color-scheme: dark)"
scheme = "slate"
toggle.icon = "lucide/moon"
toggle.name = "システムの設定に合わせる"

[project.markdown_extensions.tables]

# 見出しへのリンク（#質問カタログ など）を、GitHub と同じ形にする
[project.markdown_extensions.toc]
slugify = {{ object = "pymdownx.slugs.slugify", kwds = {{ case = "lower" }} }}

[project.markdown_extensions.pymdownx.superfences]
custom_fences = [
  {{ name = "mermaid", class = "mermaid", format = "pymdownx.superfences.fence_code_format" }},
]
"""

# 最初のページの見出しの下に足す行
HOME_LINKS = "[アプリを開く]({app})・[GitHub]({repo})"

# 元の URL（/walkthrough/）は、最初のページへ移す（GitHub の About が指している）
MOVED_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0; url=../">
<link rel="canonical" href="{site}">
<title>StoreChat の説明</title>
<script>location.replace("../" + location.hash)</script>
</head>
<body><p><a href="../">StoreChat の説明</a>へ移動します。</p></body>
</html>
"""

API_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>StoreChat API 仕様</title>
<link rel="icon" href="assets/icon.svg">
<style>
body { margin: 0; }
.try-it { margin: 0; padding: 10px 20px; font: 14px/1.6 system-ui, sans-serif; background: #f4f6f8; border-bottom: 1px solid #d9dee3; }
</style>
</head>
<body>
<p class="try-it">API を試し打ちするには、<a href="https://storechat-api-6mle2qyxsa-an.a.run.app/docs">API 自身のページ（/docs）</a>を開きます（ADR-0022）。</p>
<redoc spec-url="openapi.yaml"></redoc>
<script src="https://cdn.jsdelivr.net/npm/redoc@2.5.0/bundles/redoc.standalone.js"
  integrity="sha384-4vOjrBu7SuDWXcAw1qFznVLA/sKL+0l4nn+J1HY8w7cpa6twQEYuh4b0Cwuo7CyX"
  crossorigin="anonymous"></script>
</body>
</html>
"""


def documents() -> list[tuple[str, list[tuple[str, str]]]]:
    """README.ja.md の「ドキュメント」の節を、（分類, [（パス, 内容）]）の一覧にする。分類は ### の見出し。"""
    section = (ROOT / "README.ja.md").read_text(encoding="utf-8").split("## ドキュメント", 1)[1].split("\n## ", 1)[0]
    parts = re.split(r"^### (.+)$", section, flags=re.M)  # [前置き, 分類, 表, 分類, 表, …]
    row = r"^\| \[[^\]]+\]\(([^)]+)\) \| (.+) \|$"
    return [(group, re.findall(row, table, flags=re.M)) for group, table in zip(parts[1::2], parts[2::2])]


def heading(page: Path) -> str:
    """ページの最初の見出し。"""
    return re.search(r"^# (.+)$", page.read_text(encoding="utf-8"), flags=re.M)[1]


def entry(path: str, description: str) -> str | dict | None:
    """文書 1 つのメニューの項目。メニューに出さない文書は、None。"""
    target = ROOT / path
    if path == "openapi.yaml":
        return {"API 仕様": SITE + "api.html"}
    if target == TOUR:
        return {TOUR_NAME: TOUR_PAGE}
    if target == HOME:
        return {heading(target): "index.md"}
    if target.is_dir() and target.is_relative_to(DOCS):
        # フォルダは、README.md（一覧のページ）だけをメニューに出す。残りのページは、一覧から開く
        return {description.split("（")[0]: (target / "README.md").relative_to(DOCS).as_posix()}
    if target.is_relative_to(DOCS):
        return target.relative_to(DOCS).as_posix()
    return None  # docs/ の外の文書は、GitHub で読む。メニューには出さない


def menu() -> list:
    """メニュー（Zensical の nav）を作る。分類と並びは、README の順。

    最初の分類はメニューにそのまま並べ、ほかの分類は折りたたむ。
    """
    def items(rows: list[tuple[str, str]]) -> list:
        return [item for item in (entry(path, description) for path, description in rows) if item]

    (_, starters), *groups = documents()
    return items(starters) + [{group: items(rows)} for group, rows in groups]


def excerpt(file: str, pattern: str) -> tuple[int, int, str]:
    """pattern が当たる行から、同じ字下げの閉じ括弧の行までを抜き出す。（最初の行番号, 最後の行番号, コード）。

    当たる行が 1 つに決まらないときは、ページを作らない。コードが動いて、順路がずれたことに気づけるように。
    """
    text = (ROOT / file).read_text(encoding="utf-8")
    hits = [text.count("\n", 0, found.start()) for found in re.finditer(pattern, text, flags=re.M)]
    if len(hits) != 1:
        raise SystemExit(f"順路の {pattern!r} が、{file} の {len(hits)} か所に当たります。{TOUR.name} を直してください。")
    lines = text.split("\n")
    start = end = hits[0]
    if lines[start].endswith(("{", "(")):
        indent = lines[start][: len(lines[start]) - len(lines[start].lstrip("\t"))]
        end = next((i for i in range(start + 1, len(lines)) if lines[i].startswith((indent + "}", indent + ")"))
                    and not lines[i].endswith(("{", "("))), None)
        if end is None:
            raise SystemExit(f"順路の {pattern!r} から始まるコードの終わりが、{file} に見つかりません。")
    return start + 1, end + 1, textwrap.dedent("\n".join(lines[start : end + 1]))


def adr_links(text: str) -> str:
    """順路の説明の「ADR-0008」を、サイトの ADR のページへのリンクにする。"""
    return re.sub(r"ADR-(\d{4})", lambda m: f"[{m[0]}](adr/{next((DOCS / 'adr').glob(m[1] + '-*.md')).name})", text)


def tour_page() -> str:
    """「コードの順路」のページの Markdown を作る。"""
    tour = json.loads(TOUR.read_text(encoding="utf-8"))
    source = TOUR.relative_to(ROOT).as_posix()
    parts = [
        f"# {TOUR_NAME}",
        # 長い行は、横にスクロールさせずに折り返す（このページだけ）
        "<style>article pre > code { white-space: pre-wrap; }</style>",
        f"**{tour['title']}**。{tour['description']}",
        "コードは、このページを作るときに、実際のファイルから抜き出している。"
        f"順路のもとは [`{source}`]({REPO}/blob/main/{source}) で、VS Code の拡張機能 CodeTour でも同じ順にたどれる。",
    ]
    for step in tour["steps"]:
        file = step["file"]
        first, last, code = excerpt(file, step["pattern"])
        parts += [
            f"## {step['title']}",
            adr_links(step["description"]),
            f"[`{file}`（{first}〜{last} 行）]({REPO}/blob/main/{file}#L{first}-L{last})",
            f"```{Path(file).suffix[1:]}\n{code}\n```",
        ]
    return "\n\n".join(parts) + "\n"


def toml(value) -> str:
    """nav を、TOML の 1 行にする。"""
    if isinstance(value, list):
        return "[" + ", ".join(toml(item) for item in value) + "]"
    if isinstance(value, dict):
        return "{ " + ", ".join(f"{toml(key)} = {toml(item)}" for key, item in value.items()) + " }"
    return json.dumps(value, ensure_ascii=False)


def rewrite(page: Path, link: str) -> str:
    """page（元の docs/ の中）にある link が、サイトにないものを指すなら、URL にする。"""
    path, mark, anchor = link.partition("#")
    if not path or re.match(r"[a-z]+:", path):
        return link
    target = (page.parent / path).resolve()
    if target == HOME:
        return Path(os.path.relpath(DOCS / "index.md", page.parent)).as_posix() + mark + anchor
    if target == ROOT / "openapi.yaml":
        return SITE + "api.html"
    if not target.exists() or not target.is_relative_to(ROOT):
        return link
    if target.is_relative_to(DOCS) and (target.is_file() or (target / "README.md").is_file()):
        return link
    kind = "tree" if target.is_dir() else "blob"
    return f"{REPO}/{kind}/main/{target.relative_to(ROOT).as_posix()}{mark}{anchor}"


def main() -> None:
    shutil.rmtree(WORK, ignore_errors=True)
    shutil.copytree(DOCS, WORK / "docs")
    for source in DOCS.rglob("*.md"):
        text = source.read_text(encoding="utf-8")
        text = re.sub(r'(\]\(|href=")([^)"\s]+)', lambda m: m[1] + rewrite(source, m[2]), text)
        name = source.relative_to(DOCS)
        if source == HOME:
            links = HOME_LINKS.format(app=APP, repo=REPO)
            text = re.sub(r"^(# .+\n)", lambda m: f"{m[1]}\n{links}\n", text, count=1, flags=re.M)
            name = Path("index.md")
        (WORK / "docs" / name).write_text(text, encoding="utf-8")
    (WORK / "docs" / HOME.relative_to(DOCS)).unlink()
    (WORK / "docs" / TOUR_PAGE).write_text(tour_page(), encoding="utf-8")
    (WORK / "docs" / "assets").mkdir(exist_ok=True)
    shutil.copy(STYLE, WORK / "docs" / "assets" / "site.css")
    shutil.copy(ICON, WORK / "docs" / "assets" / "icon.svg")
    nav = menu()
    (WORK / "zensical.toml").write_text(CONFIG.format(site=SITE, repo=REPO, nav=toml(nav)), encoding="utf-8")
    subprocess.run(["zensical", "build"], cwd=WORK, check=True)
    shutil.copy(ROOT / "openapi.yaml", WORK / "site" / "openapi.yaml")
    (WORK / "site" / "api.html").write_text(API_PAGE, encoding="utf-8")
    moved = WORK / "site" / HOME.stem
    moved.mkdir()
    (moved / "index.html").write_text(MOVED_PAGE.format(site=SITE), encoding="utf-8")


if __name__ == "__main__":
    main()
