#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API リファレンスは、タグごとの Redoc のページで見せる。元の docs/ は変えない。
「コードツアー」のページは、.tours/ のツアーの説明と、実際のファイルから抜き出したコードで作る（scripts/docs_tour.py）。ツアー 1 本が、タブ 1 つ（TOURS）。ステップは、そのタブに縦に並ぶ。先頭の「概要」は、ツアーの表。
左のメニューは PAGES の順。中身の多い項目は、ページの上のタブ（TABS）で分ける。タブ 1 つが 1 ページ。
同じページの文書は、見出しを 1 段下げてつなげる。
文書を足すときは、PAGES か TABS に足す（ADR は、1 本ずつ別のページになる）。PAGES・TABS・TOURS は scripts/docs_common.py にある。
色は、アプリにそろえる（scripts/docs-site.css）。ロゴとタブの絵は、フクロウ（scripts/docs-icon.svg）。
左のメニューは、細い帯に畳める。広い画面では、ヘッダーをなくして、その部品を左の欄に移す（scripts/docs-sidebar.ts）。
zensical が要る。
"""
import html
import json
import os
import re
import shutil
import subprocess
from pathlib import Path

import yaml  # Zensical に付いてくる（pymdown-extensions が要る）

from docs_common import (
    API_PAGE,
    APP,
    BEFORE_TABS,
    BEFORE_TITLE,
    DOCS,
    ICON,
    MOVED_PAGE,
    PAGES,
    REPO,
    ROOT,
    SCRIPT,
    SITE,
    STYLE,
    TABS,
    TOUR_SCRIPT,
    WORK,
    anchor_of,
    moved_script,
    split_part,
    tab_bar,
)
from docs_tour import tour_page, write_tour_redirects


# openapi.yaml の所に入れるもの。仕様そのものは、タグごとに分けた仕様を、Redoc の別のページで見せる（題は、ページの題だけにする）
def api_tags() -> list[str]:
    """TABS の api の、タブのタグ（タブの順）。"""
    return [wanted[0] for _, _, parts in TABS["api"] for _, wanted in map(split_part, parts)]


def view_name(tag: str) -> str:
    """Redoc の枠のファイル名（拡張子なし）。タグ名をそのまま使うと、広告ブロッカーが analytics を含む名前を止めて枠が空になるため、番号にする。"""
    return f"api-view-{api_tags().index(tag) + 1}"


def api_frame(tag: str) -> str:
    return f'<iframe class="api-frame" src="{view_name(tag)}.html" title="API リファレンス（{tag}）"></iframe>'


def api_overview(title: str) -> str:
    """API リファレンスの先頭のタブ（概要）。全 API の表（分類の列・検索欄つき）と、表の下に認証の手順（2 行）。役割の決まり（info.description）は、表に置かず、Scalar の /docs に任せる。行を押すと、そのタグのタブの、その操作の位置へ飛ぶ
    （飛ぶ処理は docs-sidebar.ts。操作の位置は、Redoc の #operation/<operationId>）。バージョン（info.version）は出さない。"""
    spec = yaml.safe_load((ROOT / "openapi.yaml").read_text(encoding="utf-8"))
    tabs = {split_part(part)[1][0]: (page, label) for page, label, parts in TABS["api"] for part in parts}
    rows = []
    open_paths = []  # トークンが要らない操作（認証の手順の 2 行目に出す）
    for tag in api_tags():
        page, label = tabs[tag]
        group = []
        for path, item in spec["paths"].items():
            for method, op in item.items():
                if method not in ("get", "post", "put", "patch", "delete") or tag not in op.get("tags", []):
                    continue
                if not op.get("operationId"):
                    raise SystemExit(f"{method.upper()} {path} に operationId がありません（表の行から、操作の位置へ飛べません）。")
                token = "不要" if op.get("security", spec.get("security")) == [] else "トークン"
                if token == "不要":
                    open_paths.append(path)
                # 分類は、メソッドとパスの前に置く。同じ分類が続く行は、2 行目から文字を薄く消す（文字は残る。検索と読み上げのため。絞り込み後の並びは docs-sidebar.ts が付け直す）
                same = " same" if group else ""
                group.append(
                    f'<tr><td class="row-cat{same}">{label}</td><td><span class="api-method {method}">{method.upper()}</span></td>'
                    f'<td><code>{html.escape(path)}</code></td>'
                    f'<td><a href="{page}/#operation/{op["operationId"]}">{html.escape(op["summary"])}</a></td><td>{token}</td></tr>')
        rows.extend(group)
    head = "<tr><th>分類</th><th>メソッド</th><th>パス</th><th>内容</th><th>認証</th></tr>"
    search = '<input type="search" class="row-search" placeholder="パスと内容で絞り込む" aria-label="パスと内容で絞り込む">'
    table = (f'<div class="row-table">{search}<div class="row-list row-list-fill"><table><thead>{head}</thead><tbody>{"".join(rows)}</tbody></table></div>'
             '<p class="row-empty" hidden>該当する API はありません。</p></div>')
    no_token = "と".join(f"<code>{html.escape(p)}</code>" for p in open_paths)
    auth = ('<div class="api-auth"><p>認証</p><ol>'
            '<li><code>POST /login</code> に、Identity Platform（Google のログインの仕組み）の ID トークンを送ると、API のトークンと、その期限が返る。</li>'
            f'<li>それ以降の API には、<code>Authorization: Bearer &lt;トークン&gt;</code> を付ける。{no_token} は、付けなくてよい。</li></ol></div>')
    return "\n\n".join([f"# {title}", tab_bar("api", "api", title), table, auth]) + "\n"


# 試し打ちは、API 自身が返すページ（Scalar）を、各操作の「Try it」が、右の欄の枠に開く。ページは API と同じ場所から出るので、CORS は要らない（ADR-0022）
TRY_URL = "https://storechat-api-s33nbbb4da-an.a.run.app/docs"

CONFIG = """[project]
site_name = "Walkthrough"
site_url = "{site}"
repo_url = "{repo}"
docs_dir = "docs"
site_dir = "site"
nav = {nav}
extra_css = ["assets/site.css"]
extra_javascript = ["assets/sidebar.js"]

# ページの下の「Made with Zensical」は出さない（公式の設定。Zensical は MIT で、表示の義務はない）
[project.extra]
generator = false

[project.theme]
language = "ja"
logo = "assets/icon.svg"
favicon = "assets/icon.svg"

# 配色は、システムの設定に合わせる。ボタン（広い画面では左の欄の下、狭い画面ではヘッダー）で、ライト・ダークに切り替えられる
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


def sections(text: str) -> list[tuple[str, str]]:
    """文書を、見出し 2 で分ける。（題, 本文）。最初の見出し 2 より前の部分の題は ""。"""
    lines = text.split("\n")
    marks = [(number, title) for number, title in headings(text) if lines[number].startswith("## ")]
    bounds = [0, *(number for number, _ in marks), len(lines)]
    titles = ["", *(title for _, title in marks)]
    return [(title, "\n".join(lines[a:b]).strip("\n")) for title, a, b in zip(titles, bounds, bounds[1:])]


def piece(part, titles: tuple[str, ...]) -> tuple[Path, str]:
    """入れるもの 1 つの（元の文書, 本文）。題の前の部分を含まない節は、見出し 2 のままにする。

    文書の題がページの題か、タブの名前（titles）と同じなら、題は 1 回だけ出す。題の下に本文がなく、題だけの節も、見出しにしない（下の見出しが先頭になる）。
    """
    document, wanted = split_part(part)
    source = DOCS / document
    text = source.read_text(encoding="utf-8")
    if wanted is None:
        return source, demote(text)
    found = dict(sections(text))
    chosen = "\n\n".join(found[name] for name in wanted)
    if "" not in wanted:
        return source, chosen
    if any(chosen.startswith(f"# {t}\n") for t in titles) or "\n" not in found[""]:
        return source, chosen.split("\n", 1)[1].strip("\n")
    return source, demote(chosen)


def all_pages():
    """（ページのファイル名, 題名, 入れるもの, タブのまとまり）。タブのある項目は、タブの数のページになる。"""
    for name, title, documents in PAGES:
        if name in TABS:
            for page, _, parts in TABS[name]:
                yield page, title, parts, name
        else:
            yield name, title, documents, None


def layout() -> dict[Path, tuple[str, str, dict[str, tuple[str, str]]]]:
    """文書ごとの（置くページ, 文書の題の #…, 見出しの #… の読み替え →（ページ, #…））。

    つなげたページでは、同じ見出しに番号が付く（_1）。元の文書の #…（GitHub の形）から引けるようにする。
    """
    place, chosen = {}, {}
    for name, title, parts, group in all_pages():
        on_page: set[str] = set()
        top = anchor_of(title, on_page, "_")
        label = next(label for page, label, _ in TABS[group] if page == name) if group else None
        for part in parts:
            document, wanted = split_part(part)
            if document == "openapi.yaml":
                anchor_of("API 仕様", on_page, "_")
                continue
            source = DOCS / document
            if len(parts) == 1 and not group:
                place[source] = (f"{name}.md", "", {})
                continue
            if wanted is not None:
                chosen.setdefault(source, set()).update(wanted)
            content = source.read_text(encoding="utf-8")
            lines, in_document, section = content.split("\n"), set(), ""
            for number, text in headings(content):
                old = anchor_of(text, in_document, "-")
                if lines[number].startswith("## "):
                    section = text
                if wanted is None or section in wanted:
                    # ページの題と同じ文書の題は、出さない（piece）。その #… は、ページの題にする
                    repeated = wanted is not None and lines[number] in (f"# {title}", f"# {label}")
                    # 題だけの節（piece が出さない）の #… は、ページの先頭
                    bare = wanted is not None and "" in wanted and lines[number].startswith("# ") and "\n" not in dict(sections(content))[""]
                    new = top if repeated else "" if bare else anchor_of(text, on_page, "_")
                    place.setdefault(source, (f"{name}.md", new, {}))[2][old] = (f"{name}.md", new)
                    if wanted is not None and "" in wanted and lines[number].startswith("# "):
                        # 文書の題を持つタブが、その文書への（節のない）リンクの行き先。先のメニューのタブに、文書の一部が移っていても
                        place[source] = (f"{name}.md", new, place[source][2])

    for source, titles in chosen.items():
        lost = [t for t, _ in sections(source.read_text(encoding="utf-8")) if t not in titles]
        if lost:
            raise SystemExit(f"{source.name} の節 {'、'.join(lost)} が、どのタブにもありません。TABS に足してください。")
    missing = [p for p in DOCS.rglob("*.md") if p not in place and not re.match(r"\d{4}-", p.name)]
    if missing:
        names = "、".join(p.relative_to(DOCS).as_posix() for p in missing)
        raise SystemExit(f"{names} が、どのページにも入っていません。scripts/build-docs.py の PAGES に足してください。")
    return place


def moved_anchors(place: dict, group: str, title: str) -> str:
    """タブに分ける前の /design/#… などを、今のタブの #… へ移すスクリプト（ブックマークと、よそからのリンクのため）。"""
    used: set[str] = set()
    if len(BEFORE_TABS[group]) > 1:  # 文書をつなげたページには、項目の題があった
        anchor_of(BEFORE_TITLE.get(group, title), used, "_")
    moved = {}
    for document in BEFORE_TABS[group]:
        if document == "openapi.yaml":
            anchor = anchor_of("API 仕様", used, "_")
            moved[anchor] = f"../api/#{anchor}"
            continue
        source = DOCS / document
        in_document: set[str] = set()
        for _, text in headings(source.read_text(encoding="utf-8")):
            key = anchor_of(text, in_document, "-")
            page, new = place[source][2].get(key, (place[source][0], key))  # 1 つの文書だけのページ（plan.md など）は、見出しの対応表が空
            old = anchor_of(text, used, "_")
            if page != f"{group}.md":
                moved[old] = f"{'' if group == 'index' else '../'}{Path(page).stem}/#{new}"
            elif new != old:
                moved[old] = f"#{new}"
    return moved_script(moved)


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
        if anchor:
            destination, anchor = anchors.get(anchor, (destination, anchor))
        else:
            anchor = top
        if destination == out and anchor:
            return f"#{anchor}"
        relative = Path(os.path.relpath(DOCS / destination, here)).as_posix()
        return f"{relative}#{anchor}" if anchor else relative
    if target.is_relative_to(DOCS) and target.is_file():
        return Path(os.path.relpath(target, here)).as_posix() + mark + anchor
    kind = "tree" if target.is_dir() else "blob"
    return f"{REPO}/{kind}/main/{target.relative_to(ROOT).as_posix()}{mark}{anchor}"


def write_moved_pages(place: dict) -> None:
    """まとめる前の URL（例: /prd/）に、まとめた先へ移すページを置く。今のページがある URL には、置かない（その古い #… は、そのページの先頭のスクリプトが移す）。"""
    pages = {name for name, _, _, _ in all_pages()}
    for source, (destination, top, anchors) in place.items():
        old = source.relative_to(DOCS).with_suffix("")
        if old.name == "README":
            old = old.parent
        new = Path(destination).stem
        if old.as_posix() == new or old.as_posix() in pages:
            continue
        up = "../" * len(old.parts)
        url = up + ("" if new == "index" else f"{new}/")
        # タブをまたいで分けた文書は、#… ごとに移す先が違う
        other = {was: f"{up}{Path(page).stem}/#{now}" for was, (page, now) in anchors.items() if page != destination}
        title = next(title for name, title, _, _ in all_pages() if name == new)
        folder = WORK / "site" / old
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "index.html").write_text(MOVED_PAGE.format(
            url=url, mark=f"#{top}" if top else "", title=title,
            other=json.dumps(other, ensure_ascii=False)), encoding="utf-8")


def only_tag(spec: dict, tag: str) -> dict:
    """spec から、タグ 1 つの操作だけを残した仕様を作る。"""
    paths = {}
    for path, item in spec["paths"].items():
        kept = {k: v for k, v in item.items() if not (isinstance(v, dict) and "tags" in v and tag not in v["tags"])}
        if any(isinstance(v, dict) and tag in v.get("tags", []) for v in kept.values()):
            paths[path] = kept
    return {**spec, "tags": [t for t in spec.get("tags", []) if t["name"] == tag], "paths": paths}


def untag(spec: dict) -> dict:
    """操作から tags を外す。Redoc は、タグの見出し（タブと同じ名前）を描かず、左のメニューに操作を直接並べる。"""
    paths = {path: {k: ({kk: vv for kk, vv in v.items() if kk != "tags"} if isinstance(v, dict) else v) for k, v in item.items()}
             for path, item in spec["paths"].items()}
    return {**{k: v for k, v in spec.items() if k != "tags"}, "paths": paths}


def api_page(spec_url: str, single: bool, search: bool, info: bool = True, tag: str = "") -> str:
    """Redoc のページ。single は、左のメニューを出さないとき（タグごとのページ。全 API の表は、概要のタブ）。search は、左のメニューの検索を出すとき。info は、全体の説明を出すとき。
    tag は、タグごとのページのタグ（各操作に「Try it」を足す。全体のページは空）。"""
    classes = " ".join(c for c, on in (("single", single), ("no-info", not info)) if on)
    return (API_PAGE.read_text(encoding="utf-8").replace("__SPEC__", spec_url).replace("__CLASSES__", classes)
            .replace("__MENU__", "0px" if single else "220px").replace("__NOSEARCH__", "false" if search else "true")
            .replace("__TAG__", tag).replace("__TRYURL__", TRY_URL))


def write_api_pages() -> None:
    """全体の仕様と Redoc のページ（api.html）、タグごとの仕様とページ（api-view-<番号>.html / .json）を置く。"""
    site = WORK / "site"
    spec = yaml.safe_load((ROOT / "openapi.yaml").read_text(encoding="utf-8"))
    tags = [t["name"] for t in spec["tags"]]
    tabs = api_tags()
    if sorted(tags) != sorted(tabs):
        raise SystemExit(f"openapi.yaml のタグ（{'、'.join(tags)}）と、TABS の api のタブ（{'、'.join(tabs)}）が合っていません。")
    shutil.copy(ROOT / "openapi.yaml", site / "openapi.yaml")
    (site / "api.html").write_text(api_page("openapi.yaml", single=False, search=True), encoding="utf-8")
    for tag in tags:
        part = only_tag(spec, tag)
        if not part["paths"]:
            raise SystemExit(f"openapi.yaml に、タグ {tag} の操作がありません。")
        (site / f"{view_name(tag)}.json").write_text(json.dumps(untag(part), ensure_ascii=False, default=str), encoding="utf-8")
        (site / f"{view_name(tag)}.html").write_text(api_page(f"{view_name(tag)}.json", single=True, search=False, info=False, tag=tag), encoding="utf-8")


def write_script(target: Path) -> None:
    """ブラウザは TypeScript を読めないので、型を取り除いて配る（Node 24 の機能。型の検査は、CI の tsc）。
    動きは SCRIPT（メニュー・ヘッダー・図・表）と TOUR_SCRIPT（コードツアー）に分けて書き、つなげて 1 本で配る。"""
    source = SCRIPT.read_text(encoding="utf-8") + "\n" + TOUR_SCRIPT.read_text(encoding="utf-8")
    code = ("const fs = require('node:fs'); const { stripTypeScriptTypes } = require('node:module'); "
            "fs.writeFileSync(process.argv[1], stripTypeScriptTypes(fs.readFileSync(0, 'utf8')))")
    subprocess.run(["node", "-e", code, str(target)], input=source, encoding="utf-8", check=True)


def main() -> None:
    shutil.rmtree(WORK, ignore_errors=True)
    shutil.copytree(DOCS, WORK / "docs")
    place = layout()

    def linked(source: Path, body: str, out: str) -> str:
        return re.sub(r'(\]\(|href="|src=")([^)"\s]+)', lambda m: m[1] + rewrite(source, m[2], out, place), body)

    # つなげる文書の写しを消してから、ページを書く（design.md は、両方の名前）
    for source in DOCS.rglob("*.md"):
        copy = WORK / "docs" / source.relative_to(DOCS)
        if source in place:
            copy.unlink()
        else:
            out = source.relative_to(DOCS).as_posix()
            copy.write_text(linked(source, source.read_text(encoding="utf-8"), out), encoding="utf-8")
    for name, title, parts, group in all_pages():
        out = f"{name}.md"
        if name == "api":
            content = api_overview(title)
        elif not parts:
            content = tour_page(name)
            if name != group:
                label = next(label for page, label, _ in TABS[group] if page == name)
                content = f"---\ntitle: {title}（{label}）\n---\n\n{content}"
        elif len(parts) == 1 and not group:
            source = DOCS / parts[0]
            content = linked(source, source.read_text(encoding="utf-8"), out)
        else:
            blocks = [f"# {title}"]
            if group:
                blocks.append(tab_bar(group, name, title))
            if name == "index":
                blocks.append(HOME_LINKS.format(app=APP, repo=REPO))  # タブの行の位置を、ほかのページとそろえるため、行の下に置く
            if name in BEFORE_TABS:  # タブに分ける前から、1 つのページだったもの（今は、別のメニューのタブでもよい）
                blocks.append(moved_anchors(place, name, title))
            label = next(label for page, label, _ in TABS[group] if page == name) if group else None
            first = None
            for part in parts:
                if split_part(part)[0] == "openapi.yaml":
                    blocks.append(api_frame(split_part(part)[1][0]))
                    continue
                source, body = piece(part, (title, label))
                first = body if first is None else first
                blocks.append(linked(source, body, out))
            heading = first.split("\n", 1)[0] if first is not None else ""
            if group and heading.startswith("## ") and heading[3:].startswith(label):
                blocks[1] = blocks[1].replace('<nav class="page-tabs"', '<nav class="page-tabs same-title"', 1)  # 先頭の見出しが、タブの名前と同じ、または名前で始まる（「ADR の INDEX」など）。CSS が見えなくする
            content = "\n\n".join(blocks) + "\n"
            if group and name != group:
                content = f"---\ntitle: {title}（{label}）\n---\n\n{content}"
        (WORK / "docs" / out).write_text(content, encoding="utf-8")

    (WORK / "docs" / "assets").mkdir(exist_ok=True)
    shutil.copy(STYLE, WORK / "docs" / "assets" / "site.css")
    write_script(WORK / "docs" / "assets" / "sidebar.js")
    shutil.copy(ICON, WORK / "docs" / "assets" / "icon.svg")
    nav = [{title: f"{name}.md"} for name, title, _ in PAGES]
    (WORK / "zensical.toml").write_text(CONFIG.format(site=SITE, repo=REPO, nav=toml(nav)), encoding="utf-8")
    subprocess.run(["zensical", "build"], cwd=WORK, check=True)
    write_api_pages()
    write_moved_pages(place)
    write_tour_redirects()


if __name__ == "__main__":
    main()
