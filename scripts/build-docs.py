#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API 仕様は、Redoc の 1 ページで見せる。元の docs/ は変えない。
「コードの順路」のページは、.tours/ の順路の説明と、実際のファイルから抜き出したコードで作る。
左のメニューは PAGES の順で、1 項目が 1 ページ。同じ項目の文書は、見出しを 1 段下げてつなげる。
文書を足すときは、PAGES に足す（ADR は、1 本ずつ別のページになる）。
色は、アプリにそろえる（scripts/docs-site.css）。ロゴとタブの絵は、フクロウ（scripts/docs-icon.svg）。
左のメニューは、細い帯に畳める（scripts/docs-sidebar.js）。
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
TOUR = ROOT / ".tours" / "chat-question.tour"
STYLE = ROOT / "scripts" / "docs-site.css"
SCRIPT = ROOT / "scripts" / "docs-sidebar.js"
ICON = ROOT / "scripts" / "docs-icon.svg"
WORK = ROOT / ".site-build"
REPO = "https://github.com/Starlight-Tree/StoreChat"
SITE = "https://starlight-tree.github.io/StoreChat/"
APP = "https://storechat-web-6mle2qyxsa-an.a.run.app"

# 左のメニュー。（ページのファイル名, 題名, つなげる文書（docs/ からのパス））
PAGES = [
    ("index", "StoreChat の説明", ["walkthrough.md"]),
    ("roadmap", "ロードマップ", ["roadmap.md"]),
    ("planning", "企画と要件", ["plan.md", "users.md", "prd.md", "requirements.md"]),
    ("design", "設計", ["design-doc.md", "design.md", "data-design.md", "mock/README.md", "openapi.yaml", "adr/README.md"]),
    ("code-tour", "コードの順路", []),  # 文書ではなく、.tours/ の順路から作る
    ("verification", "検証", ["nfr-measurement.md", "design-qa.md", "test-list.md"]),
]

# openapi.yaml の所に入れる節。仕様そのものは、Redoc の別のページで見せる
API_SECTION = "## API 仕様\n\n[API 仕様（OpenAPI）を開く](" + SITE + "api.html)"

CONFIG = """[project]
site_name = "StoreChat の文書"
site_url = "{site}"
repo_url = "{repo}"
docs_dir = "docs"
site_dir = "site"
nav = {nav}
extra_css = ["assets/site.css"]
extra_javascript = ["assets/sidebar.js"]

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

# まとめる前の URL は、まとめた先の見出しへ移す（/walkthrough/ は、GitHub の About が指している）
MOVED_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0; url={url}{mark}">
<title>{title}</title>
<script>location.replace("{url}" + (location.hash || "{mark}"))</script>
</head>
<body><p><a href="{url}{mark}">{title}</a>へ移動します。</p></body>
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


def headings(text: str) -> list[tuple[int, str]]:
    """コードブロックの外の見出しの（行の番号, 見出しの文）。"""
    found, fence = [], False
    for number, line in enumerate(text.split("\n")):
        if line.lstrip().startswith("```"):
            fence = not fence
        elif not fence and (match := re.match(r"#{1,6} (.+)$", line)):
            found.append((number, match[1]))
    return found


def demote(text: str) -> str:
    """見出しを 1 段下げる。"""
    lines = text.strip("\n").split("\n")
    for number, _ in headings("\n".join(lines)):
        lines[number] = "#" + lines[number]
    return "\n".join(lines)


def anchor_of(title: str, used: set[str], separator: str) -> str:
    """見出しの文から、リンクの #… を作る。同じものが used にあれば、番号を足す。"""
    plain = re.sub(r"\[([^\]]+)\]\([^)]*\)|`", lambda m: m[1] or "", title)
    base = re.sub(r"[^\w\- ]", "", plain.strip().lower()).replace(" ", "-")
    anchor, number = base, 0
    while anchor in used:
        number += 1
        anchor = f"{base}{separator}{number}"
    used.add(anchor)
    return anchor


def layout() -> dict[Path, tuple[str, str, dict[str, str]]]:
    """文書ごとの（置くページ, 文書の題の #…, 見出しの #… の読み替え）。

    つなげたページでは、同じ見出しに番号が付く（_1）。元の文書の #…（GitHub の形）から引けるようにする。
    """
    place = {}
    for name, title, documents in PAGES:
        on_page: set[str] = set()
        anchor_of(title, on_page, "_")
        for document in documents:
            if document == "openapi.yaml":
                anchor_of("API 仕様", on_page, "_")
                continue
            if len(documents) == 1:
                place[DOCS / document] = (f"{name}.md", "", {})
                continue
            in_document: set[str] = set()
            anchors = {}
            for _, text in headings((DOCS / document).read_text(encoding="utf-8")):
                anchors[anchor_of(text, in_document, "-")] = anchor_of(text, on_page, "_")
            place[DOCS / document] = (f"{name}.md", next(iter(anchors.values())), anchors)

    missing = [p for p in DOCS.rglob("*.md") if p not in place and not re.match(r"\d{4}-", p.name)]
    if missing:
        names = "、".join(p.relative_to(DOCS).as_posix() for p in missing)
        raise SystemExit(f"{names} が、どのページにも入っていません。scripts/build-docs.py の PAGES に足してください。")
    return place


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
        "# コードの順路",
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


def rewrite(page: Path, link: str, out: str, place: dict) -> str:
    """page（元の docs/ の中）にある link を、out のページから開ける形にする。サイトにないものは、URL にする。"""
    path, mark, anchor = link.partition("#")
    if re.match(r"[a-z]+:", path):
        return link
    target = (page.parent / path).resolve() if path else page
    if target == ROOT / "openapi.yaml":
        return SITE + "api.html"
    if not target.exists() or not target.is_relative_to(ROOT):
        return link
    if target.is_relative_to(DOCS) and target.is_dir() and (target / "README.md").is_file():
        target = target / "README.md"
    here = (DOCS / out).parent
    if target in place:
        destination, top, anchors = place[target]
        anchor = anchors.get(anchor, anchor) if anchor else top
        if destination == out and anchor:
            return f"#{anchor}"
        relative = Path(os.path.relpath(DOCS / destination, here)).as_posix()
        return f"{relative}#{anchor}" if anchor else relative
    if target.is_relative_to(DOCS) and target.is_file():
        return Path(os.path.relpath(target, here)).as_posix() + mark + anchor
    kind = "tree" if target.is_dir() else "blob"
    return f"{REPO}/{kind}/main/{target.relative_to(ROOT).as_posix()}{mark}{anchor}"


def write_moved_pages(place: dict) -> None:
    """まとめる前の URL（例: /prd/）に、まとめた先へ移すページを置く。"""
    for source, (destination, top, _) in place.items():
        old = source.relative_to(DOCS).with_suffix("")
        if old.name == "README":
            old = old.parent
        new = Path(destination).stem
        if old.as_posix() == new:
            continue
        url = "../" * len(old.parts) + ("" if new == "index" else f"{new}/")
        title = next(title for name, title, _ in PAGES if name == new)
        folder = WORK / "site" / old
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "index.html").write_text(
            MOVED_PAGE.format(url=url, mark=f"#{top}" if top else "", title=title), encoding="utf-8")


def main() -> None:
    shutil.rmtree(WORK, ignore_errors=True)
    shutil.copytree(DOCS, WORK / "docs")
    place = layout()
    texts = {}
    for source in DOCS.rglob("*.md"):
        out = place[source][0] if source in place else source.relative_to(DOCS).as_posix()
        texts[source] = re.sub(r'(\]\(|href="|src=")([^)"\s]+)', lambda m: m[1] + rewrite(source, m[2], out, place),
                               source.read_text(encoding="utf-8"))

    # つなげる文書の写しを消してから、ページを書く（design.md は、両方の名前）
    for source, text in texts.items():
        copy = WORK / "docs" / source.relative_to(DOCS)
        if source in place:
            copy.unlink()
        else:
            copy.write_text(text, encoding="utf-8")
    for name, title, documents in PAGES:
        if not documents:
            content = tour_page()
        elif len(documents) == 1:
            content = texts[DOCS / documents[0]]
        else:
            sections = [API_SECTION if d == "openapi.yaml" else demote(texts[DOCS / d]) for d in documents]
            content = "\n\n".join([f"# {title}", *sections]) + "\n"
        if name == "index":
            links = HOME_LINKS.format(app=APP, repo=REPO)
            content = re.sub(r"^(# .+\n)", lambda m: f"{m[1]}\n{links}\n", content, count=1, flags=re.M)
        (WORK / "docs" / f"{name}.md").write_text(content, encoding="utf-8")

    (WORK / "docs" / "assets").mkdir(exist_ok=True)
    shutil.copy(STYLE, WORK / "docs" / "assets" / "site.css")
    shutil.copy(SCRIPT, WORK / "docs" / "assets" / "sidebar.js")
    shutil.copy(ICON, WORK / "docs" / "assets" / "icon.svg")
    nav = [{title: f"{name}.md"} for name, title, _ in PAGES]
    (WORK / "zensical.toml").write_text(CONFIG.format(site=SITE, repo=REPO, nav=toml(nav)), encoding="utf-8")
    subprocess.run(["zensical", "build"], cwd=WORK, check=True)
    shutil.copy(ROOT / "openapi.yaml", WORK / "site" / "openapi.yaml")
    (WORK / "site" / "api.html").write_text(API_PAGE, encoding="utf-8")
    write_moved_pages(place)


if __name__ == "__main__":
    main()
