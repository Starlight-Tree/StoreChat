#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API リファレンスは、タグごとの Redoc のページで見せる。元の docs/ は変えない。
「コードツアー」のページは、.tours/ のツアーの説明と、実際のファイルから抜き出したコードで作る。ツアー 1 本が、タブ 1 つ（TOURS）。ステップは、そのタブに縦に並ぶ。先頭の「概要」は、ツアーの表。
左のメニューは PAGES の順。中身の多い項目は、ページの上のタブ（TABS）で分ける。タブ 1 つが 1 ページ。
同じページの文書は、見出しを 1 段下げてつなげる。
文書を足すときは、PAGES か TABS に足す（ADR は、1 本ずつ別のページになる）。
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
import textwrap
from pathlib import Path
from urllib.parse import quote

import yaml  # Zensical に付いてくる（pymdown-extensions が要る）

ROOT = Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
TOURS_DIR = ROOT / ".tours"
STYLE = ROOT / "scripts" / "docs-site.css"
SCRIPT = ROOT / "scripts" / "docs-sidebar.ts"
ICON = ROOT / "scripts" / "docs-icon.svg"
WORK = ROOT / ".site-build"
REPO = "https://github.com/Starlight-Tree/StoreChat"
SITE = "https://starlight-tree.github.io/StoreChat/"
APP = "https://storechat-web-s33nbbb4da-an.a.run.app"

# 左のメニュー。（ページのファイル名, 題名, つなげる文書（docs/ からのパス））
PAGES = [
    ("index", "StoreChat 概要", ["walkthrough.md"]),  # 中身は TABS（説明・企画書・ロードマップ。ロードマップのページ名は roadmap のまま）
    ("planning", "要件と検証", []),  # 中身は TABS（ロードマップの Stage 2 の成果物と、その検証。ページ名は、企画と要件だったときのまま）
    ("design", "アーキテクチャ", []),  # 中身は TABS（ページ名は design のまま）
    ("design-screens", "UI デザイン", []),  # 中身は TABS（ページ名は、画面がアーキテクチャにあったときのまま）
    ("code-tour", "コードツアー", []),  # 文書ではなく、.tours/ のツアーから作る
    ("api", "API リファレンス", []),  # 中身は TABS。仕様そのものは、Redoc の別のページ（api-view-<番号>.html）を枠で見せる。調べるための資料なので、最後に置く
]

# 中身の多い項目は、ページの上のタブで分ける。タブ 1 つが 1 ページ（左のメニューは増えない）。
# （ページのファイル名, タブの名前, 入れるもの）。入れるものは、文書か、（文書, 見出し 2 の題の並び）。題の前の部分は ""。
TABS = {
    "index": [
        ("index", "全体像", [("walkthrough.md", ["", "何を作ったか", "全体の構成", "人と AI の分担"])]),
        ("plan", "企画", ["plan.md"]),  # 企画書（ロードマップの Stage 1）。「何を・なぜ」なので、入口の概要に置く
        ("walkthrough-flow", "動き方", [("walkthrough.md", ["質問 1 つの流れ"])]),
        ("walkthrough-decisions", "判断と失敗", [("walkthrough.md", ["設計の判断", "AI が間違えた所"])]),
        ("walkthrough-checks", "確かめ方と直し方", [("walkthrough.md", ["確かめ方", "直すなら、どこを触るか"])]),
        # ここからロードマップ（全体の地図）。Stage の順
        ("roadmap", "ロードマップ", [("roadmap.md", ["", "前提条件", "開発方針（TDD・ADR）", "参考資料"])]),
        # 開発フローの表（6 行。Stage の列が、下の各 Stage へのリンク）と、その Stage 1〜6 を 1 つのタブに並べる
        ("roadmap-flow", "開発フロー", [("roadmap.md", ["開発フロー", "Stage 1 企画", "Stage 2 要件定義", "Stage 3 設計", "Stage 4 MVP 開発", "Stage 5 機能拡張", "Stage 6 検証と仕上げ"])]),
        ("roadmap-gate", "品質ゲート", [("roadmap.md", ["品質ゲート"])]),
    ],
    "planning": [
        ("planning", "ペルソナ", ["users.md"]),  # 文書の題は「利用者と業務」（聞き取り・ペルソナ・業務フロー）。名前は、PRD のひな形で一般的な「ペルソナ」にしたので、題の見出しは隠れない
        ("planning-prd", "PRD", ["prd.md"]),
        ("planning-features", "機能一覧", [("requirements.md", ["", "機能一覧", "受入条件（MVP）"])]),
        ("planning-questions", "質問カタログ", [("requirements.md", ["質問カタログ"])]),
        ("planning-nfr", "非機能要件", [("requirements.md", ["非機能要件"])]),
        ("verification-tests", "テストリスト", ["test-list.md"]),  # 機能と質問ごとのテスト（ロードマップの 3-9）
        ("verification", "実測と評価", ["nfr-measurement.md"]),  # 非機能要件の実測（ロードマップの 4-13）。要件の番号（N-02 など）で指す。ページ名は、検証のメニューだったときのまま
        ("verification-evals", "評価の結果", ["eval-results.md"]),  # 予測の比較・質問の評価・会話の探索（MLflow から書き出す。ADR-0054）
    ],
    "design-screens": [
        ("design-screens", "画面設計", [("design.md", ["画面設計"])]),
        ("design-mock", "モック", ["mock/README.md"]),
        ("design-qa", "デザイン QA", ["design-qa.md"]),
    ],
    "design": [
        ("design", "Design Doc", ["design-doc.md"]),
        ("design-stack", "技術スタック", [("roadmap.md", ["技術スタック"])]),  # 「どう作るか」なので、手順のロードマップでなく、構成図（Design Doc）の次に置く。元の文書は roadmap.md のまま
        ("design-data", "データ設計", ["data-design.md"]),
        ("design-er", "ER 図", [("design.md", ["ER 図"])]),  # データ設計の項目を、テーブルにしたもの
        ("design-db", "DB スキーマ", [("design.md", ["DB スキーマ"])]),
        ("design-folders", "ディレクトリ構成", [("design.md", ["", "ディレクトリ構成"])]),  # コードに近い層なので、データの後ろ（C4 は Container → Component → Code の順）
        ("design-adr", "ADR", ["adr/README.md"]),
    ],
    # API リファレンスは、先頭が「概要」（決まりと、全 API の表。openapi.yaml から作る）。ほかは、タグ（openapi.yaml の tags）ごとのタブ。
    # タグの数と合わないときは、サイトの作成が失敗する
    "api": [
        ("api", "概要", []),
        ("api-auth", "ログイン", [("openapi.yaml", ["auth"])]),
        ("api-analytics", "集計", [("openapi.yaml", ["analytics"])]),
        ("api-forecast", "予測", [("openapi.yaml", ["forecast"])]),
        ("api-chat", "チャット", [("openapi.yaml", ["chat"])]),
        ("api-system", "監視", [("openapi.yaml", ["system"])]),
    ],
}

# ツアーの構成図（手で書く。上から下へ読む）。箱はファイル、中の行はステップ、箱の中の箱は、そのファイルが呼ぶ先。
# 右の札は、外とのやり取り（⇄ 問い合わせて返事を受ける、← 読む、→ 書く）。小見出しは、ツアーのファイルの phases を番号で指す。
# ステップが番号の順に 1 回ずつ、自分のファイルの箱に入っていないと、ビルドを止める（tour_flow）
def flow_phase(index: int) -> tuple:
    return ("phase", index)


def flow_box(file: str, *nodes: tuple) -> tuple:
    return ("box", file, nodes)


def flow_step(number: int, label: str, tag: str = "") -> tuple:
    return ("step", number, label, tag)


def flow_note(label: str, tag: str) -> tuple:
    return ("note", label, tag)


def flow_arrow(label: str = "") -> tuple:
    return ("arrow", label)


FLOW_USER = ("user",)

CHAT_FLOW = (
    flow_phase(0),
    flow_box("main.go", flow_step(1, "部品をつなぐ")),
    flow_phase(1),
    FLOW_USER, flow_arrow("POST /chat"),
    flow_box("server.go", flow_step(2, "本人を確認")), flow_arrow(),
    flow_box("chat.go", flow_step(3, "会話を作る")), flow_arrow(),
    flow_box("service.go",
             flow_step(4, "上限確認・質問記録", "⇄ DB"),
             flow_step(5, "断る質問を見分ける"),
             flow_box("claude.go", flow_step(6, "道具の名前と引数", "⇄ Claude")),
             flow_step(7, "選ばれた道具に分ける"),
             flow_step(8, "引数を確かめて集計", "⇄ DB"),
             flow_note("結果を記録", "→ DB")),
    flow_arrow("答え"), FLOW_USER,
)

# 予測は、先に作っておく側（Python）と、聞かれて返す側（Go）に分かれる
FORECAST_FLOW = (
    flow_phase(0),
    flow_box("run.py",
             flow_step(1, "予測を作る"),
             flow_step(2, "売上を読む", "← DB"),
             flow_box("model.py", flow_step(3, "28 日先を予測")),
             flow_step(4, "28 日隠して点数を出す"),
             flow_step(5, "予測と点数を入れる", "→ DB")),
    flow_phase(1),
    FLOW_USER, flow_arrow("GET /forecasts"),
    flow_box("http/forecast.go",
             flow_step(6, "指定を受け取る"),
             flow_box("postgres/forecast.go", flow_step(7, "最新の予測を読む", "← DB"))),
    flow_arrow("返事"), FLOW_USER,
)

# ツアー 1 本の決まり。slug は、タブのページのファイル名（code-tour-<slug>）。name は、分類（概要の表の列。タブの名前は id）。順番が、タブと概要の表の順
# id は、ツアーの ID（分類の頭文字の大文字と、2 桁の連番。チャットの 2 本目は C-02）。注意: C-01 は、チャット機能の要件の番号と同じ文字列（本人が、頭文字だけの形を選んだ）。ほかの文書から指すので、順番を変えても変えない。一度使った番号は、使い回さない
# legacy は、タブに分ける前の /code-tour/#… と、ツアーが 1 本だったときの /code-tour-<n>/ を、このツアーのステップへ移すもの
TOURS = [
    {"slug": "chat", "id": "C-01", "name": "チャット", "file": "chat-question.tour", "flow": CHAT_FLOW, "legacy": True},
    {"slug": "forecast", "id": "F-01", "name": "予測", "file": "forecast.tour", "flow": FORECAST_FLOW},
]

if len({tour["id"] for tour in TOURS}) != len(TOURS):
    raise SystemExit("TOURS の id が重なっています。")

# API リファレンスと同じ形。先頭の「概要」はツアーの表、そのあとは、ツアー 1 本が 1 つのタブ（ステップは、そのページに縦に並ぶ）。
# TABS の名前は ID（C-01・F-01）。開いているタブだけ、広い画面では後ろに題を足す（tab_bar）。分類は、ID の頭文字と、概要の表の「分類」の列で分かる
TABS["code-tour"] = [("code-tour", "概要", [])] + [(f"code-tour-{tour['slug']}", tour["id"], []) for tour in TOURS]

# タブに分ける前は、1 項目が 1 ページだった。そのときの順（同じ見出しに付く番号は、この順で決まる）
BEFORE_TITLE = {"planning": "企画と要件", "verification": "検証"}  # メニューの名前を変えたもの。古い #… の番号は、そのときの名前で決まる
BEFORE_TABS = {
    "index": ["walkthrough.md"],
    "roadmap": ["roadmap.md"],
    "planning": ["plan.md", "users.md", "prd.md", "requirements.md"],
    "design": ["design-doc.md", "design.md", "data-design.md", "mock/README.md", "openapi.yaml", "adr/README.md"],
    "verification": ["nfr-measurement.md", "design-qa.md", "test-list.md"],
}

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

# まとめる前の URL は、まとめた先の見出しへ移す（/walkthrough/ は、GitHub の About が指している）
MOVED_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0; url={url}{mark}">
<title>{title}</title>
<script>location.replace({other}[decodeURIComponent(location.hash.slice(1))] || "{url}" + (location.hash || "{mark}"))</script>
</head>
<body><p><a href="{url}{mark}">{title}</a>へ移動します。</p></body>
</html>
"""

API_PAGE = """<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>StoreChat API リファレンス</title>
<link rel="icon" href="assets/icon.svg">
<style>
body { margin: 0; }
/* タグごとのページは、左のメニューを出さない（全 API の一覧は、サイトの概要のタブ） */
body.single .menu-content { display: none !important; }
/* 左のメニューの下に Redoc が付ける、作者（Redocly）へのリンクの帯。読むのに要らないので隠す */
#redoc :has(> a[href="https://redocly.com/redoc/"]) { display: none; }
/* 操作と操作の境目。明るい画面では、右の暗い帯に線が白く出ないよう、黒の薄い色にする。暗い画面では、Redoc の線がほぼ見えないので、色を付ける（最後の操作の下には、Redoc が引かない）。#redoc は、Redoc の指定に負けないため */
#redoc .api-content > [data-section-id^="operation/"]::after { border-bottom: 1px solid rgba(0, 0, 0, .12); }
html.dark #redoc .api-content > [data-section-id^="operation/"]::after { border-bottom-color: #3a4048; }
/* 全体の説明（StoreChat API の決まり）は、サイトの概要のタブに出すので、タグごとのページでは隠す */
body.no-info .api-content > div:has(.api-info) { display: none; }
/* ダークモード（サイトの色に合わせる） */
html.dark { color-scheme: dark; }
html.dark body { background: #15171b; color: #c3c8d0; }
/* Redoc が色を固定している見出し（AUTHORIZATIONS・QUERY PARAMETERS など）と、サーバーの説明 */
html.dark #redoc h5 { color: #9aa1ab; }
html.dark #redoc p { color: #c3c8d0; }
/* 右の欄を、1 枚のカードにそろえる（.rp は、JS が右の欄に付ける）。Redoc の部品はそのまま使い、見た目だけ直す。Redoc は 2.5.0 に固定してあるので、中の並びに頼ってよい */
#redoc .rp { position: relative; padding: 24px 24px 32px; }
/* 右の欄は、画面の上に付いてくる（Redoc は付けない）。画面より高いときは、欄の中で動く。右の暗い帯は、Redoc が操作の高さいっぱいに引くので、欄が短くなっても、帯は切れない。Redoc が下に回す幅（50rem 未満）では付けない */
@media (min-width: 50rem) {
  /* Redoc は、全体を overflow: hidden で包む。hidden は、付ける先（スクロールする枠）を奪うので、はみ出しを切るだけの clip にする */
  #redoc .api-content { overflow: clip; }
  #redoc .rp { position: sticky; top: 0; align-self: flex-start; box-sizing: border-box; max-height: 100vh; overflow-y: auto; }
}
/* 「試す」は、URL の帯の右端に重ねる。押すと出る試し打ちの画面は、下の .try-panel */
.try-btn { position: absolute; top: 33px; right: 40px; z-index: 1; padding: 4px 12px; font: 600 12px/1.5 system-ui, sans-serif; color: #5bbcdc; background: transparent; border: 1px solid #5bbcdc; border-radius: 4px; cursor: pointer; }
.try-btn:hover { background: rgba(91, 188, 220, .15); }
#redoc .rp > div:first-of-type > button { border-radius: 6px; }
/* 帯（GET /sales）の開閉の矢印と、開くと出るサーバーの URL の欄は隠す。サーバーは 1 つだけで、中身は帯のパスと同じ。帯は押しても何も起きない */
#redoc .rp > div:first-of-type > button { cursor: default; pointer-events: none; }
#redoc .rp > div:first-of-type > button > svg, #redoc .rp > div:first-of-type > button + div { display: none; }
/* 小見出し（Request samples・Response samples）は、左の QUERY PARAMETERS などと同じ、小さな大文字 */
#redoc .rp h3 { margin: 24px 0 8px; font: 600 12px/1.5 system-ui, sans-serif; letter-spacing: .06em; text-transform: uppercase; color: #9aa1ab; }
/* タブと中身は 1 枚のカード。選んだタブは、白のベタ塗りでなく、下線で示す。ステータスは、色の点と番号 */
#redoc .rp h3 + div { background: rgba(0, 0, 0, .28); border: 1px solid rgba(255, 255, 255, .08); border-radius: 6px; overflow: hidden; }
#redoc .rp .react-tabs__tab-list { display: flex; gap: 4px; margin: 0; padding: 0 8px; border-bottom: 1px solid rgba(255, 255, 255, .1); }
#redoc .rp .react-tabs__tab-list li { display: flex; align-items: center; gap: 6px; margin: 0; padding: 10px 8px 8px; font: 600 13px/1.4 system-ui, sans-serif; background: transparent; border: 0; border-bottom: 2px solid transparent; border-radius: 0; opacity: .6; }
#redoc .rp .react-tabs__tab-list li::before { content: ""; width: 8px; height: 8px; border-radius: 50%; background: currentColor; }
#redoc .rp .react-tabs__tab-list li { color: #c3c8d0; }
#redoc .rp .react-tabs__tab-list li:focus { outline: none; }
#redoc .rp .react-tabs__tab-list li:focus-visible { outline: 2px solid #5bbcdc; outline-offset: -2px; }
#redoc .rp .react-tabs__tab-list li.tab-success { color: #6fcf7a; }
#redoc .rp .react-tabs__tab-list li.tab-error { color: #f08a8a; }
#redoc .rp .react-tabs__tab-list li.react-tabs__tab--selected { opacity: 1; border-bottom-color: currentColor; background: transparent; }
#redoc .rp .react-tabs__tab-panel { background: transparent; }
#redoc .rp .react-tabs__tab-panel > div { position: relative; padding: 12px 16px 16px; }
/* Content type は、はみ出していた題を消し、application/json だけを小さく。Copy などは、カードの右上に 1 行で */
#redoc .rp .react-tabs__tab-panel > div > div:first-child { margin: 0 0 8px; }
#redoc .rp .react-tabs__tab-panel > div > div:first-child > span { display: none; }
#redoc .rp .react-tabs__tab-panel > div > div:first-child > div { padding: 0; background: transparent; font: 12px/1.5 ui-monospace, monospace; color: #9aa1ab; }
#redoc .rp .rp-tools { position: absolute; top: 6px; right: 8px; display: flex; }
#redoc .rp .rp-tools button { padding: 2px 6px; font-size: 12px; color: #9aa1ab; }
#redoc .rp .rp-tools button:hover { color: #fff; }
/* 例が 2 つ以上あるときの選び枠（Example）も、題がはみ出さないように、題を枠の上に置く */
#redoc .rp span:has(+ div > select.dropdown-select) { position: static; display: block; margin: 0 0 4px; font-size: 12px; color: #9aa1ab; }
#redoc .rp div:has(> select.dropdown-select) { padding: 6px 28px 6px 10px; background: transparent; border: 1px solid rgba(255, 255, 255, .15); border-radius: 4px; }
/* 「テスト」を押すと、右のカードの代わりに、試し打ちの画面を、その欄の中に出す（左の説明は、そのまま見える）。「← 戻る」でカードに戻る */
#redoc .rp.testing > :not(.try-panel) { display: none; }
#redoc .rp.testing { padding: 16px; }
.try-panel { display: flex; flex-direction: column; gap: 12px; }
.try-bar { display: flex; align-items: center; gap: 12px; font: 600 13px/1.4 system-ui, sans-serif; color: #c3c8d0; }
.try-back { padding: 4px 10px; font: 600 12px/1.5 system-ui, sans-serif; color: #5bbcdc; background: transparent; border: 1px solid #5bbcdc; border-radius: 4px; cursor: pointer; }
.try-back:hover { background: rgba(91, 188, 220, .15); }
.try-panel iframe { width: 100%; height: max(480px, calc(100vh - 96px)); border: 0; border-radius: 6px; background: #fff; }
</style>
<script>
// サイトの中の枠のときは、サイトの明暗（body の data-md-color-scheme）に合わせる。単独で開いたときは、OS の明暗に合わせる
function isDark() {
  try { if (parent !== window) return parent.document.body.getAttribute("data-md-color-scheme") === "slate"; } catch (e) {}
  return matchMedia("(prefers-color-scheme: dark)").matches;
}
document.documentElement.classList.toggle("dark", isDark());
</script>
</head>
<body class="__CLASSES__">
<div id="redoc"></div>
<script src="https://cdn.jsdelivr.net/npm/redoc@2.5.0/bundles/redoc.standalone.js"
  integrity="sha384-4vOjrBu7SuDWXcAw1qFznVLA/sKL+0l4nn+J1HY8w7cpa6twQEYuh4b0Cwuo7CyX"
  crossorigin="anonymous"></script>
<script>
// 右にコードが出る幅の境目を 75rem から 50rem へ下げ、サイトの左のメニューと、説明｜コードの 2 カラムにする
function theme(dark) {
  var sidebar = { width: "__MENU__" };
  if (!dark) return { breakpoints: { medium: "50rem" }, sidebar: sidebar };
  sidebar.backgroundColor = "#15171b";
  sidebar.textColor = "#c3c8d0";
  return {
    breakpoints: { medium: "50rem" },
    sidebar: sidebar,
    colors: { primary: { main: "#5bbcdc" }, text: { primary: "#c3c8d0", secondary: "#9aa1ab" }, border: { dark: "#2a2e35", light: "#2a2e35" } },
    typography: { color: "#c3c8d0", code: { color: "#f0a0a0", backgroundColor: "#1b1d21" }, links: { color: "#5bbcdc", visited: "#5bbcdc", hover: "#8fd3ea" } },
    schema: { nestedBackground: "#1b1d21", typeNameColor: "#9aa1ab", typeTitleColor: "#9aa1ab" },
    rightPanel: { backgroundColor: "#101216" }
  };
}
// 各操作の右の欄に、「Try it」を足す（右の欄の文言は、Redoc の Copy などと同じ英語）。押すと、API 自身の試し打ちの画面（Scalar の Test だけ）を、その操作について、右の欄の中に出す（ADR-0022）。
// 中のページは API と同じ場所から出るので、CORS は要らず、トークンは API の側だけに残る。全体のページ（api.html）では足さない
var TAG = "__TAG__", TRY_URL = "__TRYURL__", ops = {};
function closeTry() {
  var panel = document.querySelector(".try-panel");
  if (!panel) return;
  panel.parentElement.classList.remove("testing");
  panel.remove();
}
function openTry(op, right) {
  closeTry();
  var panel = document.createElement("div");
  panel.className = "try-panel";
  panel.innerHTML = '<div class="try-bar"><button type="button" class="try-back">← Back</button><span>Try it</span></div><iframe title="Try it"></iframe>';
  panel.querySelector("iframe").src = TRY_URL + "?op=" + encodeURIComponent(op.method + " " + op.path);
  panel.querySelector("button").onclick = closeTry;
  right.classList.add("testing");
  right.appendChild(panel);
  right.scrollTop = 0;
}
addEventListener("keydown", function (e) { if (e.key === "Escape") closeTry(); });
// 中のページ（/docs?op=）が、試し打ちを閉じられたと知らせてきたら、カードに戻す。送り主の場所を確かめる
addEventListener("message", function (e) { if (e.origin === new URL(TRY_URL).origin && e.data === "storechat-test-closed") closeTry(); });
function addTryButtons() {
  document.querySelectorAll('.api-content > [data-section-id^="operation/"]').forEach(function (section) {
    var right = section.firstElementChild && section.firstElementChild.children[1];
    var op = ops[section.getAttribute("data-section-id").slice("operation/".length)];
    if (!right || !op) return;
    right.classList.add("rp");
    // 帯は、押しても何も起きない（開閉を隠した）ので、Tab の順から外す
    var bar = right.querySelector(":scope > div:first-of-type > button");
    if (bar) { bar.tabIndex = -1; bar.setAttribute("aria-hidden", "true"); }
    // Copy・Expand all・Collapse all を入れた行に、印を付ける（例を切り替えると、Redoc が描き直すので、そのたびに付ける）
    right.querySelectorAll("button").forEach(function (b) {
      if (/^Copy/.test(b.textContent.trim())) b.parentElement.classList.add("rp-tools");
    });
    if (right.querySelector(".try-btn")) return;
    var button = document.createElement("button");
    button.type = "button";
    button.className = "try-btn";
    button.title = button.ariaLabel = "この API を試す";
    button.textContent = "▶ Try it";
    button.onclick = function () { openTry(op, right); };
    right.insertBefore(button, right.firstChild);
  });
}
function tryButtons() {
  fetch("__SPEC__").then(function (r) { return r.json(); }).then(function (spec) {
    Object.keys(spec.paths).forEach(function (path) {
      Object.keys(spec.paths[path]).forEach(function (method) {
        var op = spec.paths[path][method];
        if (op && op.operationId) ops[op.operationId] = { method: method.toUpperCase(), path: path };
      });
    });
    addTryButtons();
    new MutationObserver(addTryButtons).observe(document.getElementById("redoc"), { childList: true, subtree: true });
  });
}
Redoc.init("__SPEC__", { hideDownloadButton: true, disableSearch: __NOSEARCH__, theme: theme(isDark()) }, document.getElementById("redoc"), function () {
  var y = sessionStorage.getItem("api-y");
  if (y) { sessionStorage.removeItem("api-y"); scrollTo(0, +y); }
  if (TAG) tryButtons();
});
// サイトの明暗を切り替えたら、読み込み直す（位置は覚えておく）
try {
  if (parent !== window) new MutationObserver(function () {
    sessionStorage.setItem("api-y", String(scrollY));
    location.reload();
  }).observe(parent.document.body, { attributes: true, attributeFilter: ["data-md-color-scheme"] });
} catch (e) {}
</script>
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


def sections(text: str) -> list[tuple[str, str]]:
    """文書を、見出し 2 で分ける。（題, 本文）。最初の見出し 2 より前の部分の題は ""。"""
    lines = text.split("\n")
    marks = [(number, title) for number, title in headings(text) if lines[number].startswith("## ")]
    bounds = [0, *(number for number, _ in marks), len(lines)]
    titles = ["", *(title for _, title in marks)]
    return [(title, "\n".join(lines[a:b]).strip("\n")) for title, a, b in zip(titles, bounds, bounds[1:])]


def split_part(part) -> tuple[str, list[str] | None]:
    """入れるもの 1 つの（文書, 選ぶ節。全部なら None）。"""
    return part if isinstance(part, tuple) else (part, None)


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


def tab_bar(group: str, current: str, title: str) -> str:
    links = []
    for page, label, _ in TABS[group]:
        here = ' aria-current="page"' if page == current else ""
        line = '<span class="tab-line" aria-hidden="true"></span>' if page == current else ""  # 下線。ページを移るとき、CSS が滑らせる
        if group == "code-tour" and page == current != group:  # 開いているツアーのタブだけ、ID の後ろに題を足す（開いている物の名前をタブに出す）。狭い画面では、CSS が隠す
            label += f'<span class="tab-title"> {html.escape(load_tour(tour_of(page))["title"])}</span>'
        links.append(f'<a href="{"." if page == "index" else page + "/"}"{here}>{label}{line}</a>')  # 最初のページ（/）は、フォルダーを持たない
    return f'<nav class="page-tabs" aria-label="{title}の中身">{"".join(links)}</nav>'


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


def moved_script(moved: dict[str, str]) -> str:
    """開いた #… が moved にあれば、その移動先へ移すスクリプト。"""
    return ("<script>(() => { const to = " + json.dumps(moved, ensure_ascii=False)
            + "[decodeURIComponent(location.hash.slice(1))]; if (to) location.replace(to); })();</script>")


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


def adr_links(text: str) -> str:
    """ツアーの説明の「ADR-0008」を、サイトの ADR のページへのリンクにする。"""
    return re.sub(r"ADR-(\d{4})", lambda m: f"[{m[0]}](adr/{next((DOCS / 'adr').glob(m[1] + '-*.md')).name})", text)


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


def load_tour(tour: dict) -> dict:
    """ツアーのファイルを読む。"""
    return json.loads((TOURS_DIR / tour["file"]).read_text(encoding="utf-8"))


def tour_of(page: str) -> dict:
    """タブのページ（code-tour-<名前>）の、ツアー。"""
    return next(tour for tour in TOURS if page == f"code-tour-{tour['slug']}")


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
    """ツアーの実行例を、ページに埋め込む JSON にする（出し方は docs-sidebar.ts）。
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
    解説は、スクリプトが右の欄に出す（docs-sidebar.ts。動かないときは、コードの下に出る）。全部の行がどれかのまとまりに入る（split_chunks が確かめる）。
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
        # 左の列は、ディレクトリ構成（最初に出る）と構成図を、ラジオボタン（縦のアイコン）で切り替える。3 つ目の実行例は、docs-sidebar.ts が足す。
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
    return (API_PAGE.replace("__SPEC__", spec_url).replace("__CLASSES__", classes)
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
    """ブラウザは TypeScript を読めないので、型を取り除いて配る（Node 24 の機能。型の検査は、CI の tsc）。"""
    code = ("const fs = require('node:fs'); const { stripTypeScriptTypes } = require('node:module'); "
            "fs.writeFileSync(process.argv[2], stripTypeScriptTypes(fs.readFileSync(process.argv[1], 'utf8')))")
    subprocess.run(["node", "-e", code, str(SCRIPT), str(target)], check=True)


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
