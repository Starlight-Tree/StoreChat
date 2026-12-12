#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API 仕様は、Redoc の 1 ページで見せる。元の docs/ は変えない。
メニューと最初のページの一覧は、README.ja.md の「ドキュメント」の表から作る。文書を足すときは、その表に足す。
zensical が要る。
"""
import json
import re
import shutil
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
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

[project.theme]
language = "ja"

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

INDEX = """# StoreChat の文書

店舗の売上・在庫・顧客を、日本語のチャットで聞くアプリの文書です（[アプリ]({app})・[GitHub]({repo})）。

| 文書 | 内容 |
|---|---|
{rows}
"""

API_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>StoreChat API 仕様</title>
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


def documents() -> list[tuple[str, str]]:
    """README.ja.md の「ドキュメント」の表を、（パス, 内容）の一覧にする。"""
    section = (ROOT / "README.ja.md").read_text(encoding="utf-8").split("## ドキュメント", 1)[1].split("\n## ", 1)[0]
    return re.findall(r"^\| \[[^\]]+\]\(([^)]+)\) \| (.+) \|$", section, flags=re.M)


def heading(page: Path) -> str:
    """ページの最初の見出し。"""
    return re.search(r"^# (.+)$", page.read_text(encoding="utf-8"), flags=re.M)[1]


def menu() -> tuple[list, list[str]]:
    """メニュー（Zensical の nav）と、最初のページの表の行を作る。並びは、README の表の順。"""
    nav: list = [{"はじめに": "index.md"}]
    rows = []
    for path, description in documents():
        target = ROOT / path
        if path == "openapi.yaml":
            name, link = "API 仕様", SITE + "api.html"
            nav.append({name: link})
        elif target.is_dir() and target.is_relative_to(DOCS):
            # フォルダは、README.md を先頭にして、残りを名前の順に並べる
            name = description.split("（")[0]
            pages = [target / "README.md"] + sorted(p for p in target.glob("*.md") if p.name != "README.md")
            link = pages[0].relative_to(DOCS).as_posix()
            nav.append({name: [p.relative_to(DOCS).as_posix() for p in pages] if len(pages) > 1 else link})
        elif target.is_relative_to(DOCS):
            name, link = heading(target), target.relative_to(DOCS).as_posix()
            nav.append(link)
        else:  # docs/ の外の文書は、GitHub で読む
            name, link = path, f"{REPO}/blob/main/{path}"
        rows.append(f"| [{name}]({link}) | {description} |")
    return nav, rows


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
        (WORK / "docs" / source.relative_to(DOCS)).write_text(text, encoding="utf-8")
    nav, rows = menu()
    (WORK / "docs" / "index.md").write_text(INDEX.format(app=APP, repo=REPO, rows="\n".join(rows)), encoding="utf-8")
    (WORK / "zensical.toml").write_text(CONFIG.format(site=SITE, repo=REPO, nav=toml(nav)), encoding="utf-8")
    subprocess.run(["zensical", "build"], cwd=WORK, check=True)
    shutil.copy(ROOT / "openapi.yaml", WORK / "site" / "openapi.yaml")
    (WORK / "site" / "api.html").write_text(API_PAGE, encoding="utf-8")


if __name__ == "__main__":
    main()
