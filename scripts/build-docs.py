#!/usr/bin/env python3
"""ドキュメントサイトを作る（docs/adr/0018-docs-site.md）: python3 scripts/build-docs.py → .site-build/site/

docs/ の写しを作り、サイトにないもの（コードなど）へのリンクを GitHub の URL に書き換えて、
Zensical でページにする。API リファレンスは、タグごとの Redoc のページで見せる。元の docs/ は変えない。
「コードツアー」のページは、.tours/ のツアーの説明と、実際のファイルから抜き出したコードで作る。ステップ 1 つが、タブ 1 つ（TOUR_TABS）。
左のメニューは PAGES の順。中身の多い項目は、ページの上のタブ（TABS）で分ける。タブ 1 つが 1 ページ。
同じページの文書は、見出しを 1 段下げてつなげる。
文書を足すときは、PAGES か TABS に足す（ADR は、1 本ずつ別のページになる）。
色は、アプリにそろえる（scripts/docs-site.css）。ロゴとタブの絵は、フクロウ（scripts/docs-icon.svg）。
左のメニューは、細い帯に畳める。広い画面では、ヘッダーをなくして、その部品を左の欄に移す（scripts/docs-sidebar.js）。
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

import yaml  # Zensical に付いてくる（pymdown-extensions が要る）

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
    ("index", "StoreChat 概要", ["walkthrough.md"]),  # 中身は TABS（説明・企画書・ロードマップ。ロードマップのページ名は roadmap のまま）
    ("planning", "要件と検証", []),  # 中身は TABS（ロードマップの Stage 2 の成果物と、その検証。ページ名は、企画と要件だったときのまま）
    ("design", "アーキテクチャ", []),  # 中身は TABS（ページ名は design のまま）
    ("design-screens", "UI デザイン", []),  # 中身は TABS（ページ名は、画面がアーキテクチャにあったときのまま）
    ("api", "API リファレンス", []),  # 中身は TABS。仕様そのものは、Redoc の別のページ（api-view-<番号>.html）を枠で見せる
    ("code-tour", "コードツアー", []),  # 文書ではなく、.tours/ のツアーから作る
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

# コードツアーのタブの名前。先頭は「概要」（ツアーの説明と、全ステップの表）。ツアーのステップ 1 つが、タブ 1 つ（ステップの題は、1 行に並べるには長いので、短くする）。
# ステップの数と合わないときは、サイトの作成が失敗する。概要のページが code-tour/、ステップ n のページが code-tour-n/
TOUR_TABS = ["1 部品", "2 トークン", "3 chat の入口", "4 上限と記録", "5 前後の確認", "6 道具の選択", "7 道具に分ける", "8 売上の例"]
# 概要タブの流れの図（手で書く）。「2.」などの番号は、ステップの番号（各ステップの見出しと同じ）。
# ツアーのファイルと番号が図から抜けたら、ビルドを止める（tour_flow）
# 先頭の %%{init}%% は、図の元の幅を本文の幅（約 900px）にほぼ収めるため。収まらないと図が縮み、文字が小さくなる（ラベルを短くし、余白を削っている）。
# messageAlign: left は、矢印の文を、矢印の左端から始める。中央のままだと、service.go と claude.go の間に置いた DB の縦の線が、文の真ん中を通る。
# DB は service.go の右隣、claude.go は右端。4〜8（service.go が質問に答える間）は、薄い色の帯（rect。透ける色なので、明暗どちらでも読める）で囲む。
TOUR_FLOW = """%%{init: {"sequence": {"mirrorActors": false, "messageAlign": "left", "messageFontSize": 16, "actorFontSize": 16, "noteFontSize": 16, "actorMargin": 20, "width": 100, "boxMargin": 6, "noteMargin": 6, "diagramMarginX": 8, "diagramMarginY": 10}}}%%
sequenceDiagram
  participant U as 利用者
  participant S as server.go
  participant H as chat.go
  participant V as service.go
  participant D as DB
  participant C as claude.go
  Note over S,C: 1. 起動のとき、main.go が部品をつなぐ
  U->>S: POST /chat
  S->>H: 2. トークンを確認
  H->>V: 3. 会話を作る
  rect rgba(0, 160, 190, 0.14)
    V->>D: 4. 上限確認・質問記録
    Note over V: 5. 断る質問を見分ける
    V->>C: 質問と道具の一覧
    C-->>V: 6. 道具の名前と引数
    Note over V: 7. 選ばれた道具に分ける
    V->>D: 8. 引数を確かめて集計
    D-->>V: 数字
    V->>D: 4. 結果を記録
  end
  V-->>H: 答え
  H-->>U: 返事
"""
TABS["code-tour"] = [("code-tour", "概要", [])] + [(f"code-tour-{i}", label, []) for i, label in enumerate(TOUR_TABS, 1)]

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
    """API リファレンスの先頭のタブ（概要）。全体の決まりと、全 API の表。行を押すと、そのタグのタブの、その操作の位置へ飛ぶ
    （飛ぶ処理は docs-sidebar.js。操作の位置は、Redoc の #operation/<operationId>）。バージョン（info.version）は出さない。"""
    spec = yaml.safe_load((ROOT / "openapi.yaml").read_text(encoding="utf-8"))
    tabs = {split_part(part)[1][0]: (page, label) for page, label, parts in TABS["api"] for part in parts}
    rows = []
    for tag in api_tags():
        page, label = tabs[tag]
        for path, item in spec["paths"].items():
            for method, op in item.items():
                if method not in ("get", "post", "put", "patch", "delete") or tag not in op.get("tags", []):
                    continue
                if not op.get("operationId"):
                    raise SystemExit(f"{method.upper()} {path} に operationId がありません（表の行から、操作の位置へ飛べません）。")
                token = "不要" if op.get("security", spec.get("security")) == [] else "トークン"
                rows.append(
                    f'<tr><td>{label}</td><td><span class="api-method {method}">{method.upper()}</span></td>'
                    f'<td><code>{html.escape(path)}</code></td>'
                    f'<td><a href="{page}/#operation/{op["operationId"]}">{html.escape(op["summary"])}</a></td><td>{token}</td></tr>')
    head = "<tr><th>分類</th><th>メソッド</th><th>パス</th><th>内容</th><th>認証</th></tr>"
    table = f'<div class="row-list"><table><thead>{head}</thead><tbody>{"".join(rows)}</tbody></table></div>'
    return "\n\n".join([f"# {title}", tab_bar("api", "api", title), spec["info"]["description"].strip(), table]) + "\n"


# 試し打ちは、API 自身が返すページ（Scalar）を、各操作の「この API を試す」が横の板の枠に開く。ページは API と同じ場所から出るので、CORS は要らない（ADR-0022）
TRY_URL = "https://storechat-api-6mle2qyxsa-an.a.run.app/docs"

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
/* 操作と操作の境目。Redoc の線（黒の 2 割・1px）は、暗い画面でほぼ見えないので、太く、はっきりした色にする（最後の操作の下には、Redoc が引かない）。#redoc は、Redoc の指定に負けないため */
#redoc .api-content > [data-section-id^="operation/"]::after { border-bottom: 1px solid #d0d5db; }
html.dark #redoc .api-content > [data-section-id^="operation/"]::after { border-bottom-color: #3a4048; }
/* 1 操作 1 画面（body.pick）。上の行で操作を選ぶと、その操作だけを出す。右の欄は、その操作の間、画面に付いてくる */
body.pick #redoc .api-content > [data-section-id^="operation/"]::after { display: none; }
body.pick #redoc .api-content > [data-section-id^="operation/"].off { display: none; }
#op-pick { position: sticky; top: 0; z-index: 10; display: flex; flex-wrap: wrap; gap: 8px; padding: 12px 24px; background: #fff; border-bottom: 1px solid #e1e4e8; }
#op-pick[hidden] { display: none; }  /* display: flex が、hidden を打ち消すので。操作が 1 本のタブでは、空の帯と線が出ていた */
#op-pick button { padding: 6px 12px; font: 500 13px/1.4 system-ui, "Noto Sans JP", sans-serif; color: #4d5560; background: transparent; border: 1px solid #d0d5db; border-radius: 999px; cursor: pointer; }
#op-pick button:hover { background: rgba(91, 188, 220, .12); }
#op-pick button[aria-current="true"] { color: #0b7a9b; border-color: #5bbcdc; background: rgba(91, 188, 220, .15); }
html.dark #op-pick { background: #15171b; border-bottom-color: #2a2e35; }
html.dark #op-pick button { color: #c3c8d0; border-color: #3a4048; }
html.dark #op-pick button[aria-current="true"] { color: #8fd3ea; border-color: #5bbcdc; }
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
/* 右の欄は、画面の上に付いてくる（Redoc は付けない）。上の行（--pick-h）の下に付き、画面より高いときは、欄の中で動く。右の暗い帯は、Redoc が操作の高さいっぱいに引くので、欄が短くなっても、帯は切れない。Redoc が下に回す幅（50rem 未満）では付けない */
@media (min-width: 50rem) {
  /* Redoc は、全体を overflow: hidden で包む。hidden は、付ける先（スクロールする枠）を奪うので、はみ出しを切るだけの clip にする */
  #redoc .api-content { overflow: clip; }
  #redoc .rp { position: sticky; top: var(--pick-h, 0px); align-self: flex-start; box-sizing: border-box; max-height: calc(100vh - var(--pick-h, 0px)); overflow-y: auto; }
}
/* 「試す」は、URL の帯の右端（開閉の矢印の左）に重ねる。押すと出る試し打ちの画面は、下の .try-panel */
.try-btn { position: absolute; top: 33px; right: 56px; z-index: 1; padding: 4px 12px; font: 600 12px/1.5 system-ui, sans-serif; color: #5bbcdc; background: transparent; border: 1px solid #5bbcdc; border-radius: 4px; cursor: pointer; }
.try-btn:hover { background: rgba(91, 188, 220, .15); }
#redoc .rp > div:first-of-type > button { border-radius: 6px; }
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
.try-panel iframe { width: 100%; height: max(480px, calc(100vh - var(--pick-h, 0px) - 96px)); border: 0; border-radius: 6px; background: #fff; }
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
<nav id="op-pick" hidden aria-label="操作を選ぶ"></nav>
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
// 1 操作 1 画面。操作の題を上の行に並べ、選んだ操作だけを出す。概要の表から来たとき（#operation/<operationId>）は、その操作を選ぶ
var current = "", START = location.hash.slice(1);  // Redoc は、描くときにハッシュを書き換えるので、最初の値を取っておく
function pickOperations() {
  var sections = [].slice.call(document.querySelectorAll('.api-content > [data-section-id^="operation/"]'));
  var bar = document.getElementById("op-pick");
  if (sections.length < 2) return;
  document.body.classList.add("pick");
  var buttons = sections.map(function (section) {
    var button = document.createElement("button");
    button.type = "button";
    button.textContent = section.querySelector("h2").textContent;
    button.onclick = function () { choose(section, true); };
    bar.appendChild(button);
    return button;
  });
  function choose(chosen, top) {
    sections.forEach(function (section, i) {
      section.classList.toggle("off", section !== chosen);
      buttons[i].setAttribute("aria-current", String(section === chosen));
    });
    current = chosen.getAttribute("data-section-id");
    closeTry();
    if (top) scrollTo(0, 0);
  }
  var want = sessionStorage.getItem("api-op") || START;
  sessionStorage.removeItem("api-op");
  choose(sections.filter(function (s) { return s.getAttribute("data-section-id") === want; })[0] || sections[0], false);
  bar.hidden = false;
  // 右の欄を付ける高さ（上の行の下）。行が 2 段になる幅もあるので、測って渡す
  function barHeight() { document.documentElement.style.setProperty("--pick-h", bar.offsetHeight + "px"); }
  barHeight();
  addEventListener("resize", barHeight);
}
Redoc.init("__SPEC__", { hideDownloadButton: true, disableSearch: __NOSEARCH__, scrollYOffset: __PICK__ ? "#op-pick" : 0, theme: theme(isDark()) }, document.getElementById("redoc"), function () {
  var y = sessionStorage.getItem("api-y");
  if (y) { sessionStorage.removeItem("api-y"); scrollTo(0, +y); }
  if (__PICK__) pickOperations();
  if (TAG) tryButtons();
});
// サイトの明暗を切り替えたら、読み込み直す（位置は覚えておく）
try {
  if (parent !== window) new MutationObserver(function () {
    sessionStorage.setItem("api-y", String(scrollY));
    if (current) sessionStorage.setItem("api-op", current);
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


def excerpt(file: str, pattern: str) -> tuple[int, int, str]:
    """pattern が当たる行から、同じ字下げの閉じ括弧の行までを抜き出す。（最初の行番号, 最後の行番号, コード）。

    当たる行が 1 つに決まらないときは、ページを作らない。コードが動いて、ツアーがずれたことに気づけるように。
    """
    text = (ROOT / file).read_text(encoding="utf-8")
    hits = [text.count("\n", 0, found.start()) for found in re.finditer(pattern, text, flags=re.M)]
    if len(hits) != 1:
        raise SystemExit(f"ツアーの {pattern!r} が、{file} の {len(hits)} か所に当たります。{TOUR.name} を直してください。")
    lines = text.split("\n")
    start = end = hits[0]
    if lines[start].endswith(("{", "(")):
        indent = lines[start][: len(lines[start]) - len(lines[start].lstrip("\t"))]
        end = next((i for i in range(start + 1, len(lines)) if lines[i].startswith((indent + "}", indent + ")"))
                    and not lines[i].endswith(("{", "("))), None)
        if end is None:
            raise SystemExit(f"ツアーの {pattern!r} から始まるコードの終わりが、{file} に見つかりません。")
    return start + 1, end + 1, textwrap.dedent("\n".join(lines[start : end + 1]))


def adr_links(text: str) -> str:
    """ツアーの説明の「ADR-0008」を、サイトの ADR のページへのリンクにする。"""
    return re.sub(r"ADR-(\d{4})", lambda m: f"[{m[0]}](adr/{next((DOCS / 'adr').glob(m[1] + '-*.md')).name})", text)


def annotate(code: str, file: str, notes: list[dict]) -> tuple[str, list[int]]:
    """ツアーのステップの notes が指す行を探す。（番号つきの注釈の一覧 HTML, ハイライトする行の番号（1 から））を返す。

    notes の pattern（部分文字列）は、抜粋の中の 1 行にだけ当たること。当たる行が 1 つに決まらないときは、ページを作らない
    （コードが動いて、注釈がずれたことに気づけるように）。番号は、行の順に付ける（コードの行の印と、注釈の番号は、CSS の数え上げでそろう）。
    """
    lines = code.split("\n")
    found = []
    for note in notes:
        hits = [i for i, line in enumerate(lines) if note["pattern"] in line]
        if len(hits) != 1:
            raise SystemExit(f"ツアーの注釈 {note['pattern']!r} が、{file} の抜粋の {len(hits)} 行に当たります（1 行だけに当たる語にしてください）。")
        found.append((hits[0], note["text"]))
    if len({i for i, _ in found}) != len(found):
        raise SystemExit(f"ツアーの注釈が、{file} の抜粋の同じ行に 2 つ付いています。")
    found.sort()
    items = "".join(f"<li>{tour_html(text)}</li>" for _, text in found)
    return (f'<ol class="tour-notes">{items}</ol>' if found else ""), [index + 1 for index, _ in found]


def tour_html(text: str) -> str:
    """ツアーの説明・注釈の文（`コード`・**太字**・ADR-0008 だけを使う Markdown）を、HTML にする。
    説明を左、コードを右に並べるページは、生の HTML のラッパーで包むので、中の Markdown は読み込まれない。"""
    out = html.escape(text, quote=False)
    out = re.sub(r"`([^`]+)`", r"<code>\1</code>", out)
    out = re.sub(r"\*\*([^*]+)\*\*", r"<strong>\1</strong>", out)
    return re.sub(r"ADR-(\d{4})", lambda m: f'<a href="adr/{next((DOCS / "adr").glob(m[1] + "-*.md")).stem}/">{m[0]}</a>', out)


def tour_flow(steps: list[dict]) -> str:
    """概要タブの流れの図。ツアーのファイルと、ステップの番号が、図に全部あるかを確かめる。"""
    for number, step in enumerate(steps, 1):
        base = Path(step["file"]).name
        if not re.search(rf"(?m)\b{number}\. ", TOUR_FLOW) or base not in TOUR_FLOW:
            raise SystemExit(f"概要の流れの図（TOUR_FLOW）に、ステップ {number}（{base}）がありません。"
                             "scripts/build-docs.py の TOUR_FLOW を直してください。")
    return "```mermaid\n" + TOUR_FLOW + "```"


def tour_page(name: str) -> str:
    """「コードツアー」のタブ 1 つの Markdown を作る。先頭の概要は、ツアーの説明と、全ステップの表。ほかは、ステップ 1 つ。"""
    tour = json.loads(TOUR.read_text(encoding="utf-8"))
    steps = tour["steps"]
    if len(steps) != len(TOUR_TABS):
        raise SystemExit(f"ツアーのステップは {len(steps)} つ、TOUR_TABS の名前は {len(TOUR_TABS)} つです。"
                         "scripts/build-docs.py の TOUR_TABS を直してください。")
    pages = [page for page, _, _ in TABS["code-tour"]][1:]  # ステップのタブ（概要を除く）
    parts = ["# コードツアー", tab_bar("code-tour", name, "コードツアー")]
    if name == "code-tour":
        # タブに分ける前の /code-tour/#… を、そのステップのタブへ移す
        used: set[str] = set()
        anchor_of("コードツアー", used, "_")
        moved = {}
        for page, step in zip(pages, steps):
            anchor = anchor_of(step["title"], used, "_")
            moved[anchor] = f"../{page}/#{anchor}"
        rows = []
        for number, (page, step) in enumerate(zip(pages, steps), 1):
            what = re.sub(r"^\d+\.\s*", "", step["title"])
            rows.append(f'<tr><td>{number}</td><td><a href="{page}/">{html.escape(what)}</a></td>'
                        f'<td><code>{html.escape(step["file"])}</code></td></tr>')
        table = (f'<div class="row-list row-list-fill"><table><thead><tr><th>ステップ</th><th>内容</th><th>ファイル</th></tr></thead>'
                 f'<tbody>{"".join(rows)}</tbody></table></div>')
        parts += [
            moved_script(moved),
            f"**{tour['title']}**。{tour['description']}",
            "**全体の流れ**（「2.」などの番号は、ステップの番号）",
            tour_flow(steps),
            table,
        ]
        return "\n\n".join(parts) + "\n"
    step = steps[pages.index(name)]
    file = step["file"]
    first, last, code = excerpt(file, step["pattern"])
    notes, marked = annotate(code, file, step.get("notes", []))
    language = Path(file).suffix[1:]
    # 注釈の行は、ハイライトする（hl_lines）。注釈の文は、左の説明の下に、番号つきで出す
    fence = f'{{ .{language} hl_lines="{" ".join(map(str, marked))}" }}' if marked else language
    parts += [
        # 長い行は、横にスクロールさせずに折り返す（このページだけ）
        "<style>article pre > code { white-space: pre-wrap; }</style>",
        # 広い画面では、説明を左、コードを右に並べる（右は、スクロールしても見える位置に付く。docs-site.css の .tour-step）。
        # ラッパーの中は生の HTML（Markdown は読み込まれない）。コードの枠だけは、そのまま読み込まれる
        '<div class="tour-step">',
        f'<div class="tour-text"><h2 id="{anchor_of(step["title"], set(), "_")}">{html.escape(step["title"], quote=False)}</h2>'
        + "".join(f"<p>{tour_html(paragraph)}</p>" for paragraph in step["description"].split("\n\n")) + notes + "</div>",
        '<div class="tour-code">',
        # 元のファイルへのリンクは、コードの上の見出し（ファイル名）にする
        f'<a class="tour-file" href="{REPO}/blob/main/{file}#L{first}-L{last}"><code>{file}</code>（{first}〜{last} 行）</a>',
        f"```{fence}\n{code}\n```",
    ]
    parts += ["</div>", "</div>"]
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


def api_page(spec_url: str, single: bool, search: bool, info: bool = True, tag: str = "", pick: bool = False) -> str:
    """Redoc のページ。single は、左のメニューを出さないとき（タグごとのページ。全 API の表は、概要のタブ）。search は、左のメニューの検索を出すとき。info は、全体の説明を出すとき。
    tag は、タグごとのページのタグ（各操作に「この API を試す」を足す。全体のページは空）。"""
    classes = " ".join(c for c, on in (("single", single), ("no-info", not info)) if on)
    return (API_PAGE.replace("__SPEC__", spec_url).replace("__CLASSES__", classes)
            .replace("__MENU__", "0px" if single else "220px").replace("__NOSEARCH__", "false" if search else "true")
            .replace("__TAG__", tag).replace("__TRYURL__", TRY_URL).replace("__PICK__", "true" if pick else "false"))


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
        (site / f"{view_name(tag)}.html").write_text(api_page(f"{view_name(tag)}.json", single=True, search=False, info=False, tag=tag, pick=sum(isinstance(v, dict) for item in part["paths"].values() for v in item.values()) >= 2), encoding="utf-8")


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
    shutil.copy(SCRIPT, WORK / "docs" / "assets" / "sidebar.js")
    shutil.copy(ICON, WORK / "docs" / "assets" / "icon.svg")
    nav = [{title: f"{name}.md"} for name, title, _ in PAGES]
    (WORK / "zensical.toml").write_text(CONFIG.format(site=SITE, repo=REPO, nav=toml(nav)), encoding="utf-8")
    subprocess.run(["zensical", "build"], cwd=WORK, check=True)
    write_api_pages()
    write_moved_pages(place)


if __name__ == "__main__":
    main()
