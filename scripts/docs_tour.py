"""コードツアーのページを作る（docs/adr/0018-docs-site.md）。scripts/build-docs.py が呼ぶ。

ツアーの説明（.tours/）と、実際のファイルから抜き出したコードで、ステップ・構成図・実行例を組む。
"""
import html
import json
import re
import textwrap
from pathlib import Path

from docs_common import (
    DOCS,
    MOVED_PAGE,
    REPO,
    ROOT,
    TABS,
    TOURS,
    WORK,
    anchor_of,
    load_tour,
    moved_script,
    split_part,
    tab_bar,
    tour_of,
)


def excerpt(file: str, pattern: str, tour_file: str) -> tuple[int, int, str]:
    """pattern が当たる行から、同じ字下げの閉じ括弧の行（Python は、字下げが戻る前の行）までを抜き出す。（最初の行番号, 最後の行番号, コード）。

    当たる行が 1 つに決まらないときは、ページを作らない。コードが動いて、ツアーがずれたことに気づけるように。
    """
    text = (ROOT / file).read_text(encoding="utf-8")
    hits = [text.count("\n", 0, found.start()) for found in re.finditer(pattern, text, flags=re.M)]
    if len(hits) != 1:
        raise SystemExit(f"ツアーの {pattern!r} が、{file} の {len(hits)} か所に当たります。{tour_file} を直してください。")
    lines = text.split("\n")
    start = end = hits[0]
    if file.endswith(".py") and lines[start].rstrip().endswith(":"):
        # Python の def: 字下げが、def の行以下に戻る行の手前まで（空行は、中に含める）
        indent = len(lines[start]) - len(lines[start].lstrip(" "))
        for i in range(start + 1, len(lines)):
            if lines[i].strip():
                if len(lines[i]) - len(lines[i].lstrip(" ")) <= indent:
                    break
                end = i
    elif lines[start].endswith(("{", "(")):
        indent = lines[start][: len(lines[start]) - len(lines[start].lstrip("\t"))]
        end = next((i for i in range(start + 1, len(lines)) if lines[i].startswith((indent + "}", indent + ")"))
                    and not lines[i].endswith(("{", "("))), None)
        if end is None:
            raise SystemExit(f"ツアーの {pattern!r} から始まるコードの終わりが、{file} に見つかりません。")
    return start + 1, end + 1, textwrap.dedent("\n".join(lines[start : end + 1]))


def split_chunks(code: str, file: str, chunks: list[dict]) -> list[tuple[dict, str]]:
    """抜粋を塊に分ける。（塊の指定, その塊のコード）の一覧を返す。塊は、pattern（部分文字列）が当たる行から、次の塊の手前まで。
    全部の行がどれかの塊に入るように、最初の塊は 1 行目から始める。pattern が 1 行に決まらない・順番が違うときは、ページを作らない。"""
    lines = code.split("\n")
    starts = []
    for chunk in chunks:
        hits = [i for i, line in enumerate(lines) if chunk["pattern"] in line]
        if len(hits) != 1:
            raise SystemExit(f"ツアーの塊 {chunk['pattern']!r} が、{file} の抜粋の {len(hits)} 行に当たります（1 行だけに当たる語にしてください）。")
        starts.append(hits[0])
    if starts[0] != 0 or starts != sorted(set(starts)):
        raise SystemExit(f"ツアーの塊は、{file} の抜粋の 1 行目から、上から順に並べてください。")
    return [(chunk, "\n".join(lines[begin:end]).strip("\n")) for chunk, begin, end in zip(chunks, starts, starts[1:] + [len(lines)])]


def tour_html(text: str) -> str:
    """ツアーの説明・注釈の文（`コード`・**太字**・ADR-0008 だけを使う Markdown）を、HTML にする。
    説明を左、コードを右に並べるページは、生の HTML のラッパーで包むので、中の Markdown は読み込まれない。"""
    out = html.escape(text, quote=False)
    out = re.sub(r"`([^`]+)`", r"<code>\1</code>", out)
    out = re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", out)
    return re.sub(r"ADR-(\d{4})", lambda m: f'<a href="adr/{next((DOCS / "adr").glob(m[1] + "-*.md")).stem}/">{m[0]}</a>', out)


def tour_flow(steps: list[dict], phases: list[str], flow: tuple, slug: str) -> str:
    """ツアーの構成図を HTML にする。全部のステップが、番号の順に 1 回ずつ、自分のファイルの箱にあるかを確かめる。"""
    found = []
    wrong = f"構成図（{slug} の flow）が、ツアーのステップと合いません。scripts/build-docs.py の図を直してください。"

    def chip(tag: str) -> str:
        return f'<span class="map-tag">{tag}</span>' if tag else ""

    def render(node: tuple, file: str) -> str:
        kind, *args = node
        if kind == "box":
            name, nodes = args
            return f'<div class="map-box"><span class="map-file">{name}</span>{"".join(render(n, name) for n in nodes)}</div>'
        if kind == "step":
            number, label, tag = args
            if not 0 < number <= len(steps) or not f"/{steps[number - 1]['file']}".endswith(f"/{file}"):
                raise SystemExit(f"{wrong}（ステップ {number} と、箱 {file!r}）")
            found.append(number)
            step = steps[number - 1]
            return (f'<a class="map-row" href="#{step_anchor(step)}" title="{html.escape(plain_title(step))}">'
                    f'<span class="map-num">{number}</span><span class="map-text">{label}</span>{chip(tag)}</a>')
        if kind == "note":
            label, tag = args
            return f'<div class="map-row map-plain"><span class="map-text">{label}</span>{chip(tag)}</div>'
        if kind == "arrow":
            return f'<div class="map-arrow">{args[0]}</div>'
        if kind == "phase":
            return f'<div class="map-phase">{html.escape(phases[args[0]])}</div>'
        return '<div class="map-end">利用者</div>'

    out = "".join(render(node, "") for node in flow)
    if found != list(range(1, len(steps) + 1)):
        raise SystemExit(f"{wrong}（図のステップ: {found}）")
    return f'<nav class="tour-map" aria-label="フロー">{out}</nav>'

# ツアーのタブのディレクトリ構成で、フォルダーの右に出す説明（docs/design.md の「ディレクトリ構成」を短くしたもの）
FOLDER_NOTES = {
    "backend/cmd/api": "起動と部品の組み立て",
    "backend/internal/http": "入口の組み立て・本人の確認",
    "backend/internal/chat": "質問に答える流れ",
    "backend/internal/chat/http": "質問の入口",
    "backend/internal/chat/claude": "Claude API の呼び出し",
    "forecaster": "予測を作る（Python）",
    "backend/internal/forecast": "予測を返す",
    "backend/internal/forecast/http": "予測の入口",
    "backend/internal/forecast/postgres": "予測の読み出し",
}

TREE_ICON = {
    "folder": '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>',
    "file": '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>',
}


def tour_tree(steps: list[dict]) -> str:
    """ツアーのファイルだけのディレクトリ構成。ファイルの横の番号はステップで、押すとそこへ飛ぶ。並びは、最初に出るステップの順。
    子がフォルダー 1 つだけのフォルダーは、1 行にまとめる。説明のフォルダーが無くなっていたら、ページを作らない。"""
    missing = [folder for folder in FOLDER_NOTES if not (ROOT / folder).is_dir()]
    if missing:
        raise SystemExit(f"FOLDER_NOTES のフォルダーがありません: {', '.join(missing)}。scripts/build-docs.py を直してください。")
    root: dict = {}
    for number, step in enumerate(steps, 1):
        *folders, name = step["file"].split("/")
        node = root
        for folder in folders:
            node = node.setdefault(folder, {})
        node.setdefault(name, []).append((number, step))

    def row(kind: str, label: str, extra: str) -> str:
        return f'<div class="tour-row tour-row-{kind}">{TREE_ICON[kind]}<span class="tour-name">{label}</span>{extra}</div>'

    def render(node: dict, prefix: str) -> str:
        items = []
        for name, child in node.items():
            if isinstance(child, list):  # ファイル（ステップの一覧を持つ）
                badges = "".join(f'<a class="tour-num" href="#{step_anchor(step)}" title="{html.escape(plain_title(step))}">{number}</a>'
                                 for number, step in child)
                items.append(f'<li>{row("file", name, badges)}</li>')
                continue
            label, path = name, prefix + name
            while len(child) == 1:
                (only, grandchild), = child.items()
                if isinstance(grandchild, list):
                    break
                label, path, child = f"{label}/{only}", f"{path}/{only}", grandchild
            note = f'<span class="tour-note">{FOLDER_NOTES[path]}</span>' if path in FOLDER_NOTES else ""
            items.append(f'<li>{row("folder", label + "/", note)}{render(child, path + "/")}</li>')
        return f'<ul>{"".join(items)}</ul>'

    return render(root, "")


def step_anchor(step: dict) -> str:
    """ステップの見出しの #…（概要の表と、古い URL の移し先が、これを指す）。"""
    return anchor_of(step["title"], set(), "_")

TOUR_SEARCH_MIN = 8  # 検索欄を出すのは、ツアーがこの数を超えてから（2 本のうちは、表を見れば足りる）


def plain_title(step: dict) -> str:
    """ステップの見出しから、先頭の番号（「3. 」）を除いたもの。"""
    return re.sub(r"^\d+\.\s*", "", step["title"])


def tour_overview() -> str:
    """「コードツアー」の先頭のタブ（概要）。ツアー1 本が 1 行の表（ID・分類・ツアー・内容）。
    ツアーの名前を押すと、そのツアーのタブへ飛ぶ。ステップへの移動は、各タブの先頭のステップの表でする。"""
    rows, moved = [], {}
    for tour in TOURS:
        data = load_tour(tour)
        page = f"code-tour-{tour['slug']}"
        rows.append(f'<tr><td>{tour["id"]}</td><td class="row-cat">{html.escape(tour["name"])}</td>'
                    f'<td><a href="{page}/">{html.escape(data["title"])}</a></td>'
                    f'<td>{tour_html(data["description"])}</td></tr>')
        if tour.get("legacy"):
            # タブに分ける前の /code-tour/#… を、そのステップへ移す
            used: set[str] = set()
            anchor_of("コードツアー", used, "_")
            for step in data["steps"]:
                anchor = anchor_of(step["title"], used, "_")
                moved[anchor] = f"../{page}/#{anchor}"
    head = "<tr><th>ID</th><th>分類</th><th>ツアー</th><th>内容</th></tr>"
    many = len(TOURS) > TOUR_SEARCH_MIN
    search = '<input type="search" class="row-search" placeholder="分類とツアーで絞り込む" aria-label="分類とツアーで絞り込む">' if many else ""
    empty = '<p class="row-empty" hidden>該当するツアーはありません。</p>' if many else ""
    table = (f'<div class="row-table">{search}<div class="row-list row-list-fill tour-overview"><table><thead>{head}</thead><tbody>{"".join(rows)}</tbody></table></div>'
             f'{empty}</div>')
    return "\n\n".join(["# コードツアー", tab_bar("code-tour", "code-tour", "コードツアー"), moved_script(moved), table]) + "\n"

LANGUAGES = {".go": "Go", ".py": "Python"}  # ツアーのコードの言語（コードの上に出す名前）


def read(path: str) -> str:
    return (ROOT / path).read_text(encoding="utf-8")


def found(pattern: str, path: str) -> re.Match:
    """実行例の値の元を、ファイルから読む。無ければ、ページを作らない。"""
    match = re.search(pattern, read(path))
    if not match:
        raise SystemExit(f"実行例の値が、{path} から読めません（{pattern}）。")
    return match


def hurl_entry(example: dict) -> tuple[str, str]:
    """実行例の要求を、E2E のテスト（Hurl）から探す。（要求 1 件分の文, 返る HTTP の番号）を返す。無ければ、ページを作らない。"""
    for block in re.split(r"(?m)^(?=(?:GET|POST|PUT|PATCH|DELETE) )", read(example["test"])):
        if not block.startswith(f"{example['method']} {{{{base_url}}}}{example['url']}\n"):
            continue
        if f"Authorization: Bearer {{{{{example['account']}}}}}" not in block:
            continue
        if "question" in example and f'"question": "{example["question"]}"' not in block:
            continue
        return block, re.search(r"(?m)^HTTP (\d+)", block)[1]
    raise SystemExit(f"実行例の要求が、テストにありません（{example['test']}: {example['method']} {example['url']} {example.get('question', '')}）。")


def constant_facts() -> dict[str, str]:
    """例に関係なく決まる値。"""
    facts = {name: found(rf'(?m)^{name} = "?([^"\n#]+?)"?\s*(?:#|$)', f"forecaster/{file}")[1]
             for name, file in (("HORIZON", "model.py"), ("TRAIN_DAYS", "model.py"), ("METHOD", "run.py"), ("METRIC", "run.py"))}
    facts["email"] = found(r"(?m)^export E2E_EMAIL=(\S+)", "scripts/e2e.sh")[1]
    return facts


def chat_facts(example: dict, facts: dict) -> None:
    """チャットの例の値。AI の返事は E2E の代役（fakeai）、データの期間は fixture.sql から読む。"""
    reply = found(rf'"{re.escape(example["question"])}":\s*\{{"(\w+)", map\[string\]any\{{(.*)\}}\}},\n', "backend/e2e/fakeai/main.go")
    facts["tool"] = reply[1]
    args = json.loads("{" + re.sub(r"\[\]string\{([^}]*)\}", r"[\1]", reply[2]) + "}")
    facts["args"] = json.dumps(args, ensure_ascii=False, separators=(",", ":"))
    tokens = found(r'"input_tokens": (\d+), "output_tokens": (\d+)', "backend/e2e/fakeai/main.go")
    facts["tokens_in"], facts["tokens_out"] = tokens[1], tokens[2]
    days = [row[0] for row in fixture_sales("backend/e2e/fixture.sql")]
    facts["data_first"], facts["data_last"] = min(days), max(days)


def fixture_sales(path: str) -> list[tuple[str, int, int]]:
    """fixture.sql の売上。（日, 店舗の番号, 金額）の一覧。"""
    section = found(r"(?s)INSERT INTO sales_daily \([^)]*\) VALUES(.*?);", path)[1]
    return [(day, int(store), int(amount))
            for day, store, amount in re.findall(r"\('([\d-]+)', (\d+), \d+, \d+, \d+, (\d+)\)", section)]


def sales_table(path: str, facts: dict) -> list[list[str]]:
    """月と店舗ごとの売上の表を、fixture.sql から作る。テストが確かめている行数・金額と違えば、ページを作らない。"""
    names = dict(re.findall(r"\((\d+), '([^']+)', \d+, '\w+'\)", read(path)))
    totals: dict[tuple[str, int], int] = {}
    for day, store, amount in fixture_sales(path):
        if facts["result.period.from"] <= day <= facts["result.period.to"]:
            totals[day[:7], store] = totals.get((day[:7], store), 0) + amount
    keys = sorted(totals)
    if len(keys) != int(facts["result.rows.count"]) or any(
            f"result.rows[{i}].sales_amount" in facts and totals[key] != int(facts[f"result.rows[{i}].sales_amount"])
            for i, key in enumerate(keys)):
        raise SystemExit(f"実行例の表が、テストの期待値と違います（{path}）。")
    stores = sorted({store for _, store in keys})
    return [["月"] + [names[str(store)] for store in stores]] + [
        [f"{int(month[5:])}月"] + [f"{totals.get((month, store), 0):,}" for store in stores]
        for month in sorted({month for month, _ in keys})]


def fill(text: str, facts: dict, where: str) -> str:
    """{{名前}} を、テストから読んだ値にする。読めていない名前があれば、ページを作らない。"""
    def value(match: re.Match) -> str:
        if match[1] not in facts:
            raise SystemExit(f"{where} の {match[0]} の値が、テストから読めません。")
        return str(facts[match[1]])
    return re.sub(r"\{\{([\w.\[\]]+)\}\}", value, text)


def api_link(call: str) -> str:
    """「POST /chat」のような呼び出しの、API リファレンスの操作の位置（ツアーのページから見た URL）。openapi.yaml に無ければ、ページを作らない。"""
    method, path = call.split(" ", 1)
    paths = found(rf"(?ms)^  {re.escape(path)}:\n(.*?)(?=^  /|^\S)", "openapi.yaml")[1]
    operation = re.search(rf"(?ms)^    {method.lower()}:\n(.*?)(?=^    \S|\Z)", paths)
    tag = operation and re.search(r"(?m)^      tags: \[(\w+)\]", operation[1])
    name = operation and re.search(r"(?m)^      operationId: (\w+)", operation[1])
    if not tag or not name:
        raise SystemExit(f"ツアーの live の {call} が、openapi.yaml にありません。")
    page = next(page for page, _, parts in TABS["api"] for _, wanted in map(split_part, parts) if wanted[0] == tag[1])
    return f"../{page}/#operation/{name[1]}"


def tour_examples(tour: dict, data: dict) -> str:
    """ツアーの実行例を、ページに埋め込む JSON にする（出し方は docs-tour.ts）。
    結果の値は、テストから読む。説明の文と、通るステップは、ツアーのファイルに書く（ビルドは、正しさまでは確かめられない）。"""
    if len(data["examples"]) != 1:  # ページは、例の切り替えを持たない
        raise SystemExit(f"{tour['file']} の実行例は、1 つにしてください。")
    constants, examples, facts_of = constant_facts(), [], {}
    for example in data["examples"]:
        block, status = hurl_entry(example)
        facts = dict(constants, question=example.get("question", ""), status=status)
        for key, count, value in re.findall(r'(?m)^jsonpath "\$\.([^"]+)" (count )?== (.+?)\s*$', block):
            facts[key + (".count" if count else "")] = value.strip('"')
        if "question" in example:
            chat_facts(example, facts)
            for key, part in re.findall(r'(?m)^jsonpath "\$\.([^"]+)" contains "([^"]*)"', block):
                if part not in facts.get(key, part):
                    raise SystemExit(f"実行例の {key} が、テストの期待値と違います（{example['test']}）。")
        facts_of[example["key"]] = facts
        body = json.dumps({"question": example["question"]}, ensure_ascii=False) if "question" in example else ""
        examples.append({
            "key": example["key"], "label": example["label"], "who": example["who"], "question": facts["question"],
            "request": f"{example['method']} {example['url']}", "body": body, "status": status, "reached": example["reached"],
            "returns": [fill(line, facts, tour["file"]) for line in example["returns"]],
            "table": sales_table(example["table"], facts) if "table" in example else None,
        })
    steps = []
    for number, step in enumerate(data["steps"], 1):
        code = excerpt(step["file"], step["pattern"], tour["file"])[2]
        chunks = []
        for chunk, piece in split_chunks(code, step["file"], step["chunks"]):
            values: dict[str, list] = {key: [] for key in facts_of}
            for item in chunk.get("values", []):
                where = f"{tour['file']} のステップ {number} の {item['line']!r}"
                if sum(item["line"] in line for line in piece.split("\n")) != 1:
                    raise SystemExit(f"{where} が、塊の 1 行に決まりません。")
                for key in item.get("for") or (facts_of if step.get("once") else
                                               [e["key"] for e in data["examples"] if number in e["reached"]]):
                    # 起動やバッチのステップ（once）の値は、例に関係ないので、定数だけで埋める
                    values[key].append([item["line"], fill(item["value"], constants if step.get("once") else facts_of[key], where)])
            unknown = set(chunk.get("skip", [])) - set(facts_of)
            if unknown:
                raise SystemExit(f"{tour['file']} の skip に、ない例があります: {unknown}")
            callee = chunk.get("calls", 0)  # この塊が呼ぶステップ（「順に追う」が、そこを回って戻る）。後ろのステップだけ
            if callee and not number < callee <= len(data["steps"]):
                raise SystemExit(f"{tour['file']} のステップ {number} の calls は、後ろのステップの番号にしてください: {callee}")
            chunks.append({"values": values, "skip": chunk.get("skip", []), "calls": callee})
        steps.append({"once": step.get("once", ""), "chunks": chunks})
    live = {"url": api_link(data["live"]["op"]), "note": data["live"]["note"]}
    payload = {"note": data["example_note"], "live": live, "examples": examples, "steps": steps}
    text = json.dumps(payload, ensure_ascii=False).replace("</", "<\\/")
    return f'<script type="application/json" id="tour-examples">{text}</script>'


def grouped_steps(steps: list[dict], phases: list[str]):
    """ステップを番号つきで順に返す。小見出しが変わる所では、その名前も返す（ほかは None）。
    先に済む所（once のあるステップ）と、聞かれて動く所で分ける。phases は、その 2 つの名前。"""
    asked = [not step.get("once") for step in steps]
    if len(phases) != 2 or asked != sorted(asked) or len(set(asked)) != 2:
        raise SystemExit("ツアーの phases は、先に済むステップ（once あり）と、そのあとのステップの、2 つの名前にしてください。")
    for number, step in enumerate(steps, 1):
        changed = number == 1 or asked[number - 1] != asked[number - 2]
        yield (phases[asked[number - 1]] if changed else None), number, step


def tour_step_table(steps: list[dict], phases: list[str]) -> str:
    """ツアーのタブの先頭の、ステップの表（狭い画面用）。概要の表と同じ形（行のどこを押しても飛ぶ）。"""
    rows = ""
    for phase, number, step in grouped_steps(steps, phases):
        if phase:
            rows += f'<tr class="row-group"><th colspan="3" scope="colgroup">{html.escape(phase)}</th></tr>'
        rows += (f'<tr><td>{number}</td><td><a href="#{step_anchor(step)}">{html.escape(plain_title(step), quote=False)}</a></td>'
                 f'<td><code title="{html.escape(step["file"])}">{html.escape(Path(step["file"]).name)}</code></td></tr>')
    return (f'<div class="row-table"><div class="row-list row-list-fill"><table><thead><tr><th>No.</th><th>ステップ</th><th>ファイル</th></tr></thead>'
            f'<tbody>{rows}</tbody></table></div></div>')


def reading_list(reads: list, piece: str, where: str) -> str:
    """まとまりの「コードを上から読む」（式のかたまりと、その日本語の読み）を HTML にする。
    式は、コードに出る順に並べる（空白の数は問わない）。コードに無い式があれば、ページを作らない（読みが古くなったことに気づけるように）。"""
    rows, at = [], 0
    for code, meaning in reads:
        hit = re.compile(r"\s+".join(map(re.escape, code.split()))).search(piece, at)
        if not hit:
            raise SystemExit(f"{where} の読み {code!r} が、コードの順にありません。")
        at = hit.end()
        rows.append(f"<dt><code>{html.escape(code, quote=False)}</code></dt><dd>{tour_html(meaning)}</dd>")
    return f'<div class="ez-reads"><p class="ez-label">コードを上から読む</p><dl>{"".join(rows)}</dl></div>'


def tour_step(step: dict, tour_file: str) -> list[str]:
    """ステップ 1 つの Markdown。上に「やること」と「なぜ」、その下に、意味のまとまりごとに、日本語の見出し・コード・解説を並べる。
    解説は、スクリプトが右の欄に出す（docs-tour.ts。動かないときは、コードの下に出る）。全部の行がどれかのまとまりに入る（split_chunks が確かめる）。
    ラッパーの中は生の HTML（Markdown は読み込まれない）で、コードの枠だけは読み込まれる。"""
    file = step["file"]
    first, last, code = excerpt(file, step["pattern"], tour_file)
    if not step.get("chunks"):
        raise SystemExit(f"ツアーのステップ {step['title']!r} に、chunks がありません。{tour_file} を直してください。")
    language = Path(file).suffix[1:]
    shown = LANGUAGES.get(Path(file).suffix, language)  # コードの上に出す言語の名前
    lead = ""
    if step.get("summary"):
        lead += f'<p class="tour-summary">{tour_html(step["summary"])}</p>'
    if step.get("why"):
        lead += f'<p class="tour-why"><span class="tour-chip">なぜ</span>{tour_html(step["why"])}</p>'
    heading = f'<h2 id="{step_anchor(step)}">{html.escape(step["title"], quote=False)}</h2>'
    # 元のファイルへのリンクは、コードの上の見出し（ファイル名）にする
    file_link = f'<a class="tour-file" href="{REPO}/blob/main/{file}#L{first}-L{last}"><code>{file}</code>（{first}〜{last} 行）<span class="tour-lang">{shown}</span></a>'
    parts = ['<div class="tour-step">', f'<div class="tour-text">{heading}{lead}</div>', '<div class="ez">', f'<div class="ez-main"><div>{file_link}</div>']
    for number, (chunk, piece) in enumerate(split_chunks(code, file, step["chunks"]), 1):
        reads = reading_list(chunk["reads"], piece, f"{tour_file} の {step['title']!r} の {chunk['label']!r}")
        parts += ['<div class="ez-g">',
                  f'<p class="ez-head"><span class="tour-num">{number}</span><span class="ez-name">{tour_html(chunk["label"])}</span></p>',
                  '<div class="ez-code">', f"```{language}\n{piece}\n```", "</div>",
                  f'<div class="ez-detail"><p>{tour_html(chunk["text"])}</p>{reads}</div>',
                  "</div>"]
    return parts + ["</div>", "</div>", "</div>"]


def tour_page(name: str) -> str:
    """「コードツアー」のタブ 1 つの Markdown を作る。先頭は概要（ツアーの表）。ほかは、ツアー 1 本（説明・ステップの表・ディレクトリ構成と構成図・全ステップ）。"""
    if name == "code-tour":
        return tour_overview()
    tour = tour_of(name)
    data = load_tour(tour)
    tree = tour_tree(data["steps"])
    flow = tour_flow(data["steps"], data["phases"], tour["flow"], tour["slug"])
    side_head = '<p class="tour-side-head">{}</p>'.format  # 左の列の中身の一番上の見出し
    parts = [
        "# コードツアー", tab_bar("code-tour", name, "コードツアー"),
        # 題と内容の 1 文は、狭い画面だけに出す。広い画面では、題はタブに出る（内容は、構成図と概要の表にある）
        f'<p class="tour-lead"><strong>{tour["id"]}　{html.escape(data["title"])}</strong>。{tour_html(data["description"])}</p>',
        # 広い画面では、左に列を付けて「左の列 / コード / 解説」の 3 列にする（docs-site.css の .tour-layout）。
        # 左の列は、ディレクトリ構成（最初に出る）と構成図を、ラジオボタン（縦のアイコン）で切り替える。3 つ目の実行例は、docs-tour.ts が足す。
        # 狭い画面では左の列を出さず、ステップの表（No.・ステップ・ファイル。行を押すと、そのステップの位置へ飛ぶ）を出す。
        '<div class="tour-layout">',
        '<div class="tour-side">'
        '<input type="radio" name="tour-side" id="tour-side-files" checked><label for="tour-side-files" title="ファイル">ファイル</label>'
        '<input type="radio" name="tour-side" id="tour-side-flow"><label for="tour-side-flow" title="フロー">フロー</label>'
        # 木の見出しは、VS Code の左の欄がフォルダー名を出すのと同じく、リポジトリ名
        f'{flow.replace(">", ">" + side_head("フロー"), 1)}<div class="tour-tree">{side_head("StoreChat")}{tree}</div>'
        '</div>',
        '<div class="tour-main">',
        # その下の欄は、狭い画面だけに出し、ディレクトリ構成（最初に出る）と構成図を切り替える（スクリプトは要らない）。
        # 表のファイルの名前は、図の箱の名前と同じ（図と結べる）。ラッパーの中は生の HTML（Markdown は読み込まれない）
        '<div class="tour-top">',
        f'<div>{tour_step_table(data["steps"], data["phases"])}</div>',
        '<div class="tour-view">'
        '<input type="radio" name="tour-view" id="tour-view-tree" checked><label for="tour-view-tree">ディレクトリ構成</label>'
        '<input type="radio" name="tour-view" id="tour-view-flow"><label for="tour-view-flow">フロー</label>'
        f'<div class="tour-tree">{tree}</div><div class="tour-flow">{flow}</div>'
        '</div>',
        '</div>',
        # 長い行は、横にスクロールさせずに折り返す（このページだけ）
        "<style>article pre > code { white-space: pre-wrap; }</style>",
        tour_examples(tour, data),
    ]
    for step in data["steps"]:
        parts += tour_step(step, tour["file"])
    return "\n\n".join(parts + ["</div>", "</div>"]) + "\n"


def write_tour_redirects() -> None:
    """古い URL に、今の同じステップの位置へ移すページを置く。ツアーが 1 本だったときの /code-tour-<n>/（legacy のツアー）と、
    ステップごとのタブだったときの /code-tour-<名前>-<n>/。"""
    for tour in TOURS:
        steps = load_tour(tour)["steps"]
        for number, step in enumerate(steps, 1):
            for old in ([f"code-tour-{number}"] if tour.get("legacy") else []) + [f"code-tour-{tour['slug']}-{number}"]:
                folder = WORK / "site" / old
                folder.mkdir(parents=True, exist_ok=True)
                (folder / "index.html").write_text(MOVED_PAGE.format(
                    url=f"../code-tour-{tour['slug']}/", mark=f"#{step_anchor(step)}", title="コードツアー", other="{}"), encoding="utf-8")
