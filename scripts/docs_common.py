"""説明サイト（scripts/build-docs.py）とコードツアー（scripts/docs_tour.py）が共に使う、設定と小さな部品。

左のメニュー（PAGES）・ページの上のタブ（TABS）・ツアー（TOURS）と構成図は、ここに書く。
"""
import html
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

DOCS = ROOT / "docs"

TOURS_DIR = ROOT / ".tours"

STYLE = ROOT / "scripts" / "docs-site.css"

SCRIPT = ROOT / "scripts" / "docs-sidebar.ts"

TOUR_SCRIPT = ROOT / "scripts" / "docs-tour.ts"

ICON = ROOT / "scripts" / "docs-icon.svg"

API_PAGE = ROOT / "scripts" / "docs-api-page.html"

WORK = ROOT / ".site-build"

REPO = "https://github.com/Starlight-Tree/StoreChat"

SITE = "https://starlight-tree.github.io/StoreChat/"

APP = "https://storechat-web-s33nbbb4da-an.a.run.app"

# 左のメニュー。（ページのファイル名, 題名）。中身は、どれも TABS
PAGES = [
    ("index", "StoreChat 概要"),  # 説明・企画書・ロードマップ。ロードマップのページ名は roadmap のまま
    ("planning", "要件と検証"),  # ロードマップの Stage 2 の成果物と、その検証。ページ名は、企画と要件だったときのまま
    ("design", "アーキテクチャ"),  # ページ名は design のまま
    ("design-screens", "UI デザイン"),  # ページ名は、画面がアーキテクチャにあったときのまま
    ("code-tour", "コードツアー"),  # 文書ではなく、.tours/ のツアーから作る
    ("api", "API リファレンス"),  # 仕様そのものは、Redoc の別のページ（api-view-<番号>.html）を枠で見せる。調べるための資料なので、最後に置く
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
    # API リファレンスは、先頭が「概要」（全 API の表と、認証の手順。表は openapi.yaml から作る）。ほかは、タグ（openapi.yaml の tags）ごとのタブ。
    # タグと合わないときは、サイトの作成が失敗する
    "api": [
        ("api", "概要", []),
        ("api-auth", "ログイン", [("openapi.yaml", ["auth"])]),
        ("api-analytics", "集計", [("openapi.yaml", ["analytics"])]),
        ("api-forecast", "予測", [("openapi.yaml", ["forecast"])]),
        ("api-chat", "チャット", [("openapi.yaml", ["chat"])]),
        ("api-home", "最初の画面", [("openapi.yaml", ["home"])]),
        ("api-preference", "覚えている設定", [("openapi.yaml", ["preference"])]),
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
             flow_step(8, "売上の条件を読む"),
             flow_step(9, "確かめて集計", "⇄ DB"),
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


def split_part(part) -> tuple[str, list[str] | None]:
    """入れるもの 1 つの（文書, 選ぶ節。全部なら None）。"""
    return part if isinstance(part, tuple) else (part, None)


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


def moved_script(moved: dict[str, str]) -> str:
    """開いた #… が moved にあれば、その移動先へ移すスクリプト。"""
    return ("<script>(() => { const to = " + json.dumps(moved, ensure_ascii=False)
            + "[decodeURIComponent(location.hash.slice(1))]; if (to) location.replace(to); })();</script>")


def load_tour(tour: dict) -> dict:
    """ツアーのファイルを読む。"""
    return json.loads((TOURS_DIR / tour["file"]).read_text(encoding="utf-8"))


def tour_of(page: str) -> dict:
    """タブのページ（code-tour-<名前>）の、ツアー。"""
    return next(tour for tour in TOURS if page == f"code-tour-{tour['slug']}")
