// 左のメニューは、細い帯（レール）に畳める。アプリの左の欄と同じで、畳んだ帯は、空いた所のどこを押しても開く。
// 畳んだかどうかは、ブラウザに覚えておく。
// 広い画面では、ヘッダーの部品（ロゴと題名・検索・明暗の切り替え・GitHub）を左の欄に移して、ヘッダーをなくす。
// 見た目は docs-site.css（広い画面だけ。狭い画面は、テーマのヘッダーと引き出しのまま）
(() => {
  const sidebar = document.querySelector(".md-sidebar--primary");
  if (!sidebar) return;
  const key = "storechat-docs-sidebar";
  const root = document.documentElement;
  const button = document.createElement("button");
  button.type = "button";
  button.className = "sidebar-toggle";
  button.innerHTML =
    '<svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M9 3v18"/></svg>';

  let refreshLogo = () => {};
  const apply = (closed) => {
    root.classList.toggle("sidebar-closed", closed);
    button.title = closed ? "メニューを開く" : "メニューを畳む";
    button.setAttribute("aria-label", button.title);
    button.setAttribute("aria-expanded", String(!closed));
    refreshLogo();
  };

  let saved = null;
  try {
    saved = localStorage.getItem(key);
  } catch {}
  sidebar.querySelector(".md-sidebar__inner").prepend(button);
  apply(saved === "closed");

  // タブのページ（/design-data/ など）は左のメニューにないので、最初のタブの項目を、選ばれた形にする
  const first = document.querySelector(".page-tabs a");
  if (first) {
    for (const link of sidebar.querySelectorAll("a.md-nav__link")) {
      if (link.href === first.href) link.classList.add("md-nav__link--active");
    }
  }

  // タブが多くて横にスクロールする行は、選んだタブが隠れていたら、見える所まで動かす（右の方のタブを選んだページで、下線が見えなくなるため）
  const bar = document.querySelector(".page-tabs");
  const current = bar && bar.querySelector("[aria-current]");
  if (current) {
    const hidden = current.offsetLeft + current.offsetWidth - (bar.scrollLeft + bar.clientWidth);
    if (hidden > 0) bar.scrollLeft += hidden;
    else if (current.offsetLeft < bar.scrollLeft) bar.scrollLeft = current.offsetLeft;
  }

  // ヘッダーの部品がそろわないとき（テーマの版が変わったときなど）は、ヘッダーのままにする
  const parts = [".md-header .md-logo", ".md-header .md-search", ".md-header__option", ".md-header__source"]
    .map((selector) => document.querySelector(selector));
  if (parts.every(Boolean)) {
    const [logo, search, palette, source] = parts;
    const homeTitle = logo.title;
    const marks = parts.map((part) => {
      const mark = document.createComment("");
      part.before(mark);
      return mark;
    });
    const box = (name) => Object.assign(document.createElement("div"), { className: name });
    const top = box("sidebar-top");
    const middle = box("sidebar-search");
    const foot = box("sidebar-foot");
    const title = Object.assign(document.createElement("a"), {
      className: "sidebar-title",
      href: logo.href,
      textContent: homeTitle,
    });
    const wide = matchMedia("(min-width: 76.25em)");
    // 畳んだ帯のロゴ（フクロウ）は、ホームへの行き先ではなく、メニューを開くボタンになる
    refreshLogo = () => {
      const label = wide.matches && root.classList.contains("sidebar-closed") ? "メニューを開く" : homeTitle;
      logo.title = label;
      logo.setAttribute("aria-label", label);
    };
    const place = () => {
      root.classList.toggle("header-moved", wide.matches);
      if (wide.matches) {
        top.append(logo, title, button);
        middle.append(search);
        foot.append(palette, source);
        sidebar.prepend(top, middle);
        sidebar.append(foot);
      } else {
        parts.forEach((part, index) => marks[index].after(part));
        sidebar.querySelector(".md-sidebar__inner").prepend(button);
        for (const element of [top, middle, foot]) element.remove();
      }
      refreshLogo();
    };
    wide.addEventListener("change", place);
    place();
  }

  sidebar.addEventListener("click", (event) => {
    const closed = root.classList.contains("sidebar-closed");
    // 畳んだ帯でも、検索・明暗の切り替え・GitHub は、押すと自分の動きだけをする（開かない）。ロゴ（フクロウ）は、押すと開く
    const onLogo = closed && event.target.closest(".md-logo");
    if (onLogo) event.preventDefault();
    else if (!button.contains(event.target) && (!closed || event.target.closest("a, button, label, input"))) return;
    apply(!closed);
    try {
      localStorage.setItem(key, closed ? "open" : "closed");
    } catch {}
  });
})();

// API リファレンスの概要の表から来たとき（#operation/<operationId>）は、Redoc の枠を、その操作の位置で開く
(() => {
  const frame = document.querySelector(".api-frame");
  if (!frame || !location.hash.startsWith("#operation/")) return;
  frame.src = frame.getAttribute("src").split("#")[0] + location.hash;
})();

// 図（Mermaid）は、クリックで画面いっぱいの窓に開き、拡大・移動できる。列の幅に縮められて文字が読めない図（ER 図など）を、元の大きさで読むため。
// テーマは図を閉じた shadow root に描くので、中身は読めない。元の文を、描き替わる前の <pre> から取っておき、窓の中で描き直す。
// 見た目は docs-site.css。
(() => {
  const sources = new WeakMap();

  // テーマが <pre> を図の枠（div.mermaid）に置き換えた瞬間に、元の文を受け取り、枠を押せるようにする
  new MutationObserver((records) => {
    for (const record of records) {
      const before = [...record.removedNodes].find((node) => node.nodeName === "PRE");
      const after = [...record.addedNodes].find((node) => node.nodeName === "DIV" && node.classList.contains("mermaid"));
      if (!before || !after) continue;
      sources.set(after, before.textContent);
      after.dataset.zoomable = "";
      after.tabIndex = 0;
      after.setAttribute("role", "button");
      after.setAttribute("aria-label", "図を全画面で開く");
    }
  }).observe(document.body, { childList: true, subtree: true });

  let viewer = null;
  let count = 0;

  const build = () => {
    const dialog = document.createElement("dialog");
    dialog.className = "diagram-viewer";
    dialog.setAttribute("aria-label", "図");
    dialog.innerHTML =
      '<div class="diagram-viewer__bar">' +
      '<button type="button" data-act="out" aria-label="縮小" title="縮小（-）">−</button>' +
      '<button type="button" data-act="in" aria-label="拡大" title="拡大（+）">＋</button>' +
      '<button type="button" data-act="fit" title="幅に合わせる（0）">全体</button>' +
      '<button type="button" data-act="one" title="元の大きさ">100%</button>' +
      '<span class="diagram-viewer__scale" aria-live="polite"></span>' +
      '<button type="button" data-act="close" aria-label="閉じる" title="閉じる（Esc）">×</button>' +
      '</div><div class="diagram-viewer__stage" tabindex="0"></div>';
    document.body.append(dialog);

    const stage = dialog.querySelector(".diagram-viewer__stage");
    const readout = dialog.querySelector(".diagram-viewer__scale");
    let svg = null;
    let width = 0;
    let height = 0;
    let scale = 1;

    // 見ている中心（cx, cy。窓の中の位置）が動かないように、拡大・縮小する
    const zoom = (next, cx = stage.clientWidth / 2, cy = stage.clientHeight / 2) => {
      next = Math.min(8, Math.max(0.2, next));
      const ratio = next / scale;
      const left = (stage.scrollLeft + cx) * ratio - cx;
      const top = (stage.scrollTop + cy) * ratio - cy;
      scale = next;
      svg.style.width = `${width * scale}px`;
      svg.style.height = `${height * scale}px`;
      stage.scrollLeft = left;
      stage.scrollTop = top;
      readout.textContent = `${Math.round(scale * 100)}%`;
    };
    // 初めは、窓の幅に合わせる（小さい図は、2 倍まで）。縦に長い図は、下へ動かして読む
    const fit = () => {
      zoom(Math.min(2, (stage.clientWidth - 32) / width));
      stage.scrollLeft = 0;
      stage.scrollTop = 0;
    };

    dialog.addEventListener("click", (event) => {
      const act = event.target.closest("button")?.dataset.act;
      if (act === "close") dialog.close();
      else if (act === "in") zoom(scale * 1.25);
      else if (act === "out") zoom(scale / 1.25);
      else if (act === "fit") fit();
      else if (act === "one") zoom(1);
    });
    dialog.addEventListener("keydown", (event) => {
      if (event.key === "+" || event.key === "=") zoom(scale * 1.25);
      else if (event.key === "-") zoom(scale / 1.25);
      else if (event.key === "0") fit();
    });
    dialog.addEventListener("close", () => stage.replaceChildren());

    // マウスは、つかんで動かす。タッチは、そのままのスクロール。Ctrl（⌘）を押しながらのホイール（トラックパッドのつまむ動き）で拡大・縮小
    let drag = null;
    stage.addEventListener("pointerdown", (event) => {
      if (event.pointerType !== "mouse" || event.button !== 0) return;
      drag = { x: event.clientX, y: event.clientY, left: stage.scrollLeft, top: stage.scrollTop };
      stage.setPointerCapture(event.pointerId);
      stage.classList.add("is-dragging");
    });
    stage.addEventListener("pointermove", (event) => {
      if (!drag) return;
      stage.scrollLeft = drag.left - (event.clientX - drag.x);
      stage.scrollTop = drag.top - (event.clientY - drag.y);
    });
    const release = () => {
      drag = null;
      stage.classList.remove("is-dragging");
    };
    stage.addEventListener("pointerup", release);
    stage.addEventListener("pointercancel", release);
    stage.addEventListener(
      "wheel",
      (event) => {
        if (!event.ctrlKey && !event.metaKey) return;
        event.preventDefault();
        const box = stage.getBoundingClientRect();
        zoom(scale * Math.exp(-event.deltaY * 0.01), event.clientX - box.left, event.clientY - box.top);
      },
      { passive: false },
    );

    dialog.setDiagram = (markup) => {
      stage.innerHTML = markup;
      svg = stage.querySelector("svg");
      const box = svg.viewBox.baseVal;
      width = box.width;
      height = box.height;
      svg.style.maxWidth = "none";
      scale = 1;
      dialog.showModal();
      fit();
      stage.focus();
    };
    return dialog;
  };

  document.addEventListener("click", (event) => {
    const host = event.target.closest?.("div.mermaid[data-zoomable]");
    if (host) show(host);
  });
  document.addEventListener("keydown", (event) => {
    const host = event.target.closest?.("div.mermaid[data-zoomable]");
    if (host && (event.key === "Enter" || event.key === " ")) {
      event.preventDefault();
      show(host);
    }
  });

  const show = async (host) => {
    const source = sources.get(host);
    if (!source || typeof mermaid === "undefined") return;
    let svg;
    try {
      ({ svg } = await mermaid.render(`__diagram_${count++}`, source));
    } catch {
      return; // 描けない図は、開かない
    }
    viewer ||= build();
    viewer.setDiagram(svg);
  };
})();

// 概要の表（API リファレンス・コードツアー）の検索欄。分類・パス・内容などの文字で行を絞る（入力のたびに、表を直接たどる）
(() => {
  document.addEventListener("input", (event) => {
    const box = event.target.closest?.("input.row-search");
    if (!box) return;
    const words = box.value.trim().toLowerCase().split(/\s+/).filter(Boolean);
    const frame = box.closest(".row-table");
    let shown = 0;
    let previous = null;
    for (const row of frame.querySelectorAll(".row-list tbody tr")) {
      const text = row.textContent.toLowerCase();
      row.hidden = !words.every((w) => text.includes(w));
      if (row.hidden) continue;
      shown++;
      // 分類の列があるとき、見えている行の中で、同じ分類が続く行は、文字を消す（絞り込みで先頭の行が消えても、分類が読める）
      const cat = row.querySelector("td.row-cat");
      if (cat) {
        cat.classList.toggle("same", previous === cat.textContent);
        previous = cat.textContent;
      }
    }
    frame.querySelector(".row-empty").hidden = shown > 0;
  });
})();

// コードツアーのステップと実行例。コードは、意味のまとまりごとに、日本語の見出しを付けて並んでいる。まとまりにカーソルを当てる（押す・キーボードで移る）と、
// 解説と「コードを上から読む」が出る（広い画面は右の欄、狭い画面はまとまりの下）。読みのある式には点線を引き、式か読みにカーソルを当てると、
// 両方に色が付く（CSS Custom Highlight API。ないブラウザーは、線と色を付けない）。例を選ぶと、解説にそのときの値を足し、通らないまとまりを薄くする。
// 「順に追う」は、実行される順に進む。「実際に実行」は、本番の Try it を開く。
// 値は、ページの #tour-examples（.tours/*.tour と、テストのファイルから、scripts/build-docs.py が作る）
(() => {
  const data = document.getElementById("tour-examples");
  const steps = [...document.querySelectorAll(".tour-step")];
  if (!data || !steps.length) return;
  const { note, live, examples, steps: spec } = JSON.parse(data.textContent);
  const make = (tag, className, text) => Object.assign(document.createElement(tag), { className: className || "", textContent: text || "" });
  const wide = matchMedia("(min-width: 60em)"); // docs-site.css の、右の欄を出す幅と同じ
  const marks = window.Highlight && CSS.highlights ? { all: new Highlight(), now: new Highlight() } : null;
  if (marks) {
    CSS.highlights.set("ez-read", marks.all);
    CSS.highlights.set("ez-read-now", marks.now);
  }

  let selected = "";
  let mark = { group: null, kind: "", text: "" }; // 「順に追う」で、いま止まっている所

  // 読みの式が、コードのどこにあるかを、順に探す。空白の数は問わない（build-docs.py の reading_list と同じ）
  const rangesOf = ({ code, words }) => {
    const nodes = [];
    const walker = document.createTreeWalker(code, NodeFilter.SHOW_TEXT);
    let text = "";
    let node;
    while ((node = walker.nextNode())) {
      nodes.push([text.length, node]);
      text += node.data;
    }
    const point = (offset) => {
      const [start, found] = nodes.findLast(([begin]) => begin <= offset);
      return [found, offset - start];
    };
    let at = 0;
    return words.map((word) => {
      const pattern = new RegExp(word.split(/\s+/).filter(Boolean).map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("\\s+"), "g");
      pattern.lastIndex = at;
      const hit = pattern.exec(text);
      if (!hit) return null;
      at = pattern.lastIndex;
      const range = document.createRange();
      range.setStart(...point(hit.index));
      range.setEnd(...point(at));
      return range;
    });
  };

  const views = steps.map((step, number) => {
    const ez = step.querySelector(".ez");
    const card = make("aside", "ez-card");
    card.setAttribute("aria-live", "polite");
    const view = { ez, card, number, active: null, pinned: null, ranges: [] };
    view.groups = [...ez.querySelectorAll(".ez-g")].map((element, index) => ({
      element, view, index,
      code: element.querySelector(".ez-code code"),
      words: [...element.querySelectorAll(".ez-reads dt")].map((term) => term.textContent),
    }));
    ez.classList.add("ez-js");
    return view;
  });

  // 解説の欄。上から、止まっている所の知らせ・まとまりの解説・例の値・コードの読み
  const render = (view) => {
    const group = view.active;
    const title = make("p", "ez-title", `${group.index + 1}. ${group.element.querySelector(".ez-name").textContent}`);
    view.card.replaceChildren(title, ...group.element.querySelector(".ez-detail").cloneNode(true).childNodes);
    const stopped = mark.group === group;
    if (stopped && mark.text) title.after(make("p", "ex-mark", mark.text));
    const example = examples.find((e) => e.key === selected);
    if (!example || (stopped && mark.kind === "call")) return; // 呼ぶ前は、まだ値がない
    if (group.element.classList.contains("ex-dim")) return title.after(make("p", "ex-mark off", "この例では通らない"));
    const values = spec[view.number].chunks[group.index].values[selected];
    if (!values.length) return;
    const box = make("div", "ez-values");
    const asked = example.question ? `${example.who}が「${example.question}」と聞いたとき` : `${example.label}（${example.who}）`;
    box.append(make("p", "ez-label", spec[view.number].once ? "このアプリでの中身" : `例：${asked}`));
    const list = box.appendChild(make("dl"));
    for (const [needle, value, stop] of values) {
      list.appendChild(make("dt")).append(make("code", "", needle));
      list.append(make("dd", stop ? "stop" : "", value));
    }
    view.card.querySelector(".ez-reads").before(box);
  };
  // 解説の欄を置く場所。広い画面は右の列、狭い画面は今のまとまりの中
  const seat = (view) => {
    const home = wide.matches ? view.ez : view.active.element;
    if (view.card.parentNode !== home) home.append(view.card);
  };
  const paint = () => {
    if (!marks) return;
    marks.all.clear();
    marks.now.clear();
    for (const view of views) for (const range of view.ranges) if (range) marks.all.add(range);
  };
  const activate = (group) => {
    const { view } = group;
    view.active = group;
    for (const other of view.groups) other.element.classList.toggle("on", other === group);
    view.ranges = rangesOf(group);
    render(view);
    seat(view);
    view.card.scrollTop = 0;
    paint();
  };
  // index 番の式と、その読みに色を付ける（-1 で消す）。欄の外に隠れている読みは、見える所へ送る
  const point = (view, index) => {
    marks?.now.clear();
    for (const node of view.card.querySelectorAll(".now")) node.classList.remove("now");
    if (index < 0) return;
    if (view.ranges[index]) marks?.now.add(view.ranges[index]);
    const term = view.card.querySelectorAll(".ez-reads dt")[index];
    if (!term) return;
    const meaning = term.nextElementSibling;
    term.classList.add("now");
    meaning.classList.add("now");
    const { card } = view;
    if (card.scrollHeight > card.clientHeight && (term.offsetTop < card.scrollTop || meaning.offsetTop + meaning.offsetHeight > card.scrollTop + card.clientHeight)) {
      card.scrollTop = term.offsetTop - 8;
    }
  };

  const bar = make("div", "ex-bar");
  bar.append(make("strong", "", "例で追う"));
  for (const [key, label] of [...examples.map((e) => [e.key, e.label]), ["", "例なし"]]) {
    const button = make("button", "", label);
    button.type = "button";
    button.dataset.ex = key;
    bar.append(button);
  }
  const run = make("button", "ex-run", "▶ 実際に実行（本番）");
  run.type = "button";
  run.setAttribute("aria-expanded", "false");
  const question = make("span", "ex-q");
  const start = make("button", "ex-main", "▶ 順に追う");
  start.type = "button";
  // 読み方の切り替え。「日本語だけ」は、コードを隠して、見出しを流れとして読む
  const reading = make("span", "ex-read", "読み方");
  for (const [label, japanese] of [["日本語＋コード", false], ["日本語だけ", true]]) {
    const button = make("button", "", label);
    button.type = "button";
    button.setAttribute("aria-pressed", String(!japanese));
    button.addEventListener("click", () => {
      for (const view of views) view.ez.classList.toggle("ja", japanese);
      for (const other of reading.querySelectorAll("button")) other.setAttribute("aria-pressed", String(other === button));
    });
    reading.append(button);
  }
  bar.append(start, run, reading, question);
  // 左の列が出る広い画面では、帯と、送るもの・返るものを、左の列の 3 つ目の切り替え「実行」に移し、
  // 「順に追う」の操作（前へ・次へ）だけを、本文の上の帯（dock）に出す
  const dock = make("div", "ex-bar ex-dock");
  const side = document.querySelector(".tour-side");
  const sideShown = matchMedia("(min-width: 76.25em)"); // docs-site.css の、左の列を出す幅と同じ
  const head = () => (sideShown.matches ? dock : bar); // 画面の上に貼り付く帯
  const tab = Object.assign(make("input"), { type: "radio", name: "tour-side", id: "tour-side-run" });
  const tabLabel = Object.assign(make("label", "", "実行"), { htmlFor: tab.id });
  const pane = make("div", "ex-pane");
  // 切り替えの上の 1 行。「実行」を開いていなくても、どの例を追っているかが分かり、押すと開く
  const peek = Object.assign(make("button", "ex-peek"), { type: "button" });
  peek.addEventListener("click", () => {
    tab.checked = true;
    tab.focus({ preventScroll: true });
  });
  side.querySelector('label[for="tour-side-files"]').after(tab, tabLabel);
  side.querySelector(".tour-side-title").after(peek);
  side.append(pane);
  const tryIt = make("div");
  const panels = make("div");
  steps[0].before(dock, tryIt, panels);

  const close = () => {
    tryIt.replaceChildren();
    run.setAttribute("aria-expanded", "false");
    document.documentElement.style.scrollPaddingTop = "";
  };
  run.addEventListener("click", () => {
    if (tryIt.firstChild) return close();
    const frame = make("iframe", "ex-live");
    frame.title = "Try it";
    frame.src = live.url;
    const note = make("p", "ex-note", live.note);
    tryIt.append(note, frame);
    run.setAttribute("aria-expanded", "true");
    // 枠は本文の上のほうに開くので、下を読んでいるときは見えない。押したらすぐ、枠まで画面を送る。
    // 中のページも、読み込みの後に自分の所（枠の上端）へ画面を送る。そのときも、上の帯に枠と説明が隠れないように、
    // 閉じるまで、帯と説明の高さの余白を取る
    const above = frame.getBoundingClientRect().top - note.getBoundingClientRect().top;
    document.documentElement.style.scrollPaddingTop = `${head().offsetHeight + (parseFloat(head().style.top) || 0) + above + 8}px`;
    frame.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  });
  // 中のページが、試し打ちを閉じたと知らせてきたら、枠を消す。送り主の場所を確かめる
  window.addEventListener("message", (event) => {
    if (event.origin === new URL(live.url).origin && event.data === "storechat-test-closed") close();
  });

  const panel = (title, lines) => {
    const box = make("div");
    box.append(make("h3", "", title), make("pre", "", lines.join("\n")));
    return box;
  };
  const draw = (example) => {
    const send = panel(`送るもの（${example.who}）`, [example.request, example.body].filter(Boolean));
    const path = make("p", "ex-note ex-path", "通るステップ　");
    steps.forEach((step, index) => {
      if (spec[index].once) return;
      const link = make("a", example.reached.includes(index + 1) ? "" : "off", String(index + 1));
      link.href = `#${step.querySelector("h2").id}`;
      path.append(link);
    });
    // 先に済むステップ（起動・予測を作る所）は、例を選んでも通らない。「順に追う」も、そのあとから始まる
    const before = spec.filter((step) => step.once).length;
    if (before) path.append(`（${before > 1 ? `1〜${before}` : "1"} は、先に済んでいる）`);
    send.append(path);
    const back = panel(`返るもの（${example.status}）`, example.returns);
    if (example.table) {
      const table = make("table", "ex-table");
      example.table.forEach((row, index) => {
        const tr = table.appendChild(make("tr"));
        for (const cell of row) tr.append(make(index ? "td" : "th", "", cell));
      });
      back.append(table);
    }
    const io = make("div", "ex-io");
    io.append(send, back);
    panels.replaceChildren(io, make("p", "ex-note", note));
  };

  // 順に追う。実行される順に、まとまりを 1 つずつ進む。別のステップを呼ぶまとまりは、呼び先を回ってから、戻ってきた所をもう一度見せる
  const player = make("div", "ex-player");
  player.hidden = true;
  const [prev, next, end] = ["← 前へ", "次へ →", "終わる"].map((label) => {
    const button = make("button", "", label);
    button.type = "button";
    return button;
  });
  next.className = "ex-main";
  const count = make("span", "ex-count");
  const where = make("span", "ex-where");
  where.setAttribute("aria-live", "polite");
  player.append(prev, next, count, where, end);
  const seatExamples = () => {
    if (sideShown.matches) {
      pane.append(bar, panels);
      dock.append(player);
      bar.style.top = "";
    } else {
      dock.before(bar);
      tryIt.after(panels);
      bar.append(player);
    }
  };
  seatExamples();

  let stops = [];
  let at = 0;
  const title = (number) => steps[number - 1].querySelector("h2").firstChild.textContent.replace(/^\d+\.\s*/, "");
  // 止まる所の一覧。値が「通らない」で終わる行だけのまとまり（何も起きない所）と、値のないまとまりは、飛ばす
  const route = (example) => {
    const out = [];
    const walk = (number, outer) => {
      const stack = [...outer, number];
      spec[number - 1].chunks.forEach((chunk, i) => {
        const group = views[number - 1].groups[i];
        if (group.element.classList.contains("ex-dim")) return;
        if (chunk.calls && example.reached.includes(chunk.calls)) {
          out.push({ group, stack, kind: "call", callee: chunk.calls });
          walk(chunk.calls, stack);
          out.push({ group, stack, kind: "back", callee: chunk.calls });
        } else if (chunk.values[example.key].some(([, value]) => !value.endsWith("通らない"))) {
          out.push({ group, stack, kind: "line" });
        }
      });
    };
    const called = new Set(spec.flatMap((step) => step.chunks.map((chunk) => chunk.calls)));
    for (const number of example.reached) if (!called.has(number)) walk(number, []);
    return out;
  };
  const unmark = () => {
    mark = { group: null, kind: "", text: "" };
    for (const node of document.querySelectorAll(".ex-idle, .ex-now")) node.classList.remove("ex-idle", "ex-now");
  };
  const go = (index) => {
    at = Math.min(stops.length - 1, Math.max(0, index));
    const { group, stack, kind, callee } = stops[at];
    unmark();
    for (const view of views) {
      for (const other of view.groups) other.element.classList.add("ex-idle");
      view.pinned?.element.removeAttribute("data-pin");
      view.pinned = null;
    }
    group.element.classList.replace("ex-idle", "ex-now");
    const text = kind === "call" ? `→ ステップ ${callee}「${title(callee)}」に入る` : kind === "back" ? `← ステップ ${callee} から戻ってきた` : "";
    mark = { group, kind, text };
    activate(group);
    count.textContent = `${at + 1} / ${stops.length}`;
    where.replaceChildren();
    stack.forEach((number, i) => {
      if (i) where.append(" › ");
      where.append(make(i === stack.length - 1 ? "b" : "span", "", `${number} ${title(number)}`));
    });
    prev.disabled = at === 0;
    next.disabled = at === stops.length - 1;
    const offset = head().offsetHeight + (parseFloat(head().style.top) || 0) + 16;
    const behavior = matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
    let top = group.element.getBoundingClientRect().top;
    if (wide.matches) {
      // 右の欄は、ステップの枠より下へは付いてこない。欄が上に隠れない所で止める
      const box = group.view.ez.getBoundingClientRect();
      top = Math.max(box.top, Math.min(top, box.bottom - group.view.card.offsetHeight));
    }
    window.scrollTo({ top: top + window.scrollY - offset, behavior });
  };
  const finish = () => {
    unmark();
    player.hidden = true;
    start.hidden = false;
    for (const view of views) render(view);
  };
  start.addEventListener("click", () => {
    if (!selected) show(examples[0].key);
    stops = route(examples.find((e) => e.key === selected));
    player.hidden = false;
    start.hidden = true;
    go(0);
    next.focus({ preventScroll: true });
  });
  prev.addEventListener("click", () => go(at - 1));
  next.addEventListener("click", () => go(at + 1));
  end.addEventListener("click", finish);
  document.addEventListener("keydown", (event) => {
    if (player.hidden || event.metaKey || event.ctrlKey || event.altKey || event.target.closest?.("input, textarea, select")) return;
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
      event.preventDefault();
      go(at + (event.key === "ArrowRight" ? 1 : -1));
    } else if (event.key === "Escape") finish();
  });

  const show = (key) => {
    selected = key;
    for (const node of document.querySelectorAll(".ex-tag, .ez-stop")) node.remove();
    for (const node of document.querySelectorAll(".ex-dim")) node.classList.remove("ex-dim");
    for (const button of bar.querySelectorAll("button[data-ex]")) button.setAttribute("aria-pressed", String(button.dataset.ex === key));
    close();
    const example = examples.find((e) => e.key === key);
    // 構成図では、選んだ例が通らないステップを、点線と薄い字にする
    for (const row of document.querySelectorAll("a.map-row")) {
      const number = Number(row.querySelector(".map-num").textContent);
      const off = !!example && !spec[number - 1].once && !example.reached.includes(number);
      row.classList.toggle("ex-off", off);
      if (off) row.setAttribute("aria-description", "この例では通らない");
      else row.removeAttribute("aria-description");
    }
    question.textContent = example?.question ? `${example.who}：「${example.question}」` : "";
    peek.textContent = !example ? "例で追う" : `例：${example.question ? `「${example.question}」` : example.label}`;
    if (example) {
      draw(example);
      steps.forEach((step, index) => {
        const { once, chunks } = spec[index];
        const skipped = !once && !example.reached.includes(index + 1);
        if (once || skipped) step.querySelector("h2").append(make("span", "ex-tag", once || "この例では通らない"));
        if (skipped) for (const node of step.querySelectorAll(".tour-text p, .ez-g")) node.classList.add("ex-dim");
        chunks.forEach((chunk, i) => {
          const { element } = views[index].groups[i];
          if (chunk.skip.includes(key)) element.classList.add("ex-dim");
          else if (!skipped && chunk.values[key].some(([, , stop]) => stop)) element.querySelector(".ez-head").append(make("span", "ez-stop", "ここで打ち切り"));
        });
      });
    } else panels.replaceChildren();
    finish();
  };
  bar.addEventListener("click", (event) => {
    const button = event.target.closest("button[data-ex]");
    if (button) show(button.dataset.ex);
  });

  for (const view of views) {
    for (const group of view.groups) {
      const { element } = group;
      let timer = 0;
      element.tabIndex = 0;
      // マウスは、当てるだけで切り替える。少し待つのは、右の欄へ向かう途中に、ほかのまとまりを横切っても変わらないようにするため。
      // 「順に追う」の間は、画面が自動で送られて下を通るだけのまとまりに、切り替わらないようにする
      element.addEventListener("pointerenter", (event) => {
        if (event.pointerType !== "mouse" || !wide.matches || view.pinned || !player.hidden) return;
        timer = setTimeout(() => view.active !== group && activate(group), 120);
      });
      element.addEventListener("pointerleave", () => {
        clearTimeout(timer);
        point(view, -1);
      });
      element.addEventListener("pointermove", (event) => {
        if (view.active !== group || event.target.closest(".ez-card")) return;
        point(view, view.ranges.findIndex((range) => range && [...range.getClientRects()].some((box) =>
          event.clientX >= box.left && event.clientX <= box.right && event.clientY >= box.top && event.clientY <= box.bottom)));
      });
      element.addEventListener("focus", () => element.matches(":focus-visible") && view.active !== group && activate(group));
      // 押すと固定する（もう一度押すと、外れる）。狭い画面では、欄が移っても、押したまとまりの位置を動かさない
      element.addEventListener("click", (event) => {
        if (event.target.closest(".ez-card, a, button")) return;
        const before = element.getBoundingClientRect().top;
        view.pinned?.element.removeAttribute("data-pin");
        view.pinned = view.pinned === group ? null : group;
        view.pinned?.element.setAttribute("data-pin", "");
        activate(group);
        window.scrollBy({ top: element.getBoundingClientRect().top - before, behavior: "instant" });
      });
      element.addEventListener("keydown", (event) => {
        if (event.target !== element || (event.key !== "Enter" && event.key !== " ")) return;
        event.preventDefault();
        element.click();
      });
    }
    // 欄の読みに当てると、コードの側の式に色を付ける
    view.card.addEventListener("pointerover", (event) => {
      const row = event.target.closest(".ez-reads dt, .ez-reads dd");
      const term = row?.tagName === "DD" ? row.previousElementSibling : row;
      point(view, term ? [...view.card.querySelectorAll(".ez-reads dt")].indexOf(term) : -1);
    });
    view.card.addEventListener("pointerleave", () => point(view, -1));
    activate(view.groups[0]);
  }
  wide.addEventListener("change", () => views.forEach(seat));
  // 画面が送られると、当てていた式がカーソルの下から外れても知らせが来ないことがあるので、色を消す
  window.addEventListener("scroll", () => views.forEach((view) => point(view, -1)), { passive: true });

  // 帯は、ページのタブの下に貼り付ける（広い画面と狭い画面で、タブの位置が違う）。右の欄は、帯の下に貼り付ける（帯の高さは、順に追うと増える）
  const tabs = document.querySelector(".page-tabs");
  const place = () => {
    const top = tabs ? (parseFloat(getComputedStyle(tabs).top) || 0) + tabs.offsetHeight : 0;
    head().style.top = `${top}px`;
    document.documentElement.style.setProperty("--ez-top", `${top + head().offsetHeight + 8}px`);
  };
  sideShown.addEventListener("change", () => {
    seatExamples();
    place();
  });
  window.addEventListener("resize", place);
  const resized = new ResizeObserver(place);
  resized.observe(bar);
  resized.observe(dock);
  place();
  show(examples[0].key);
  // 上に例を足した分、#ステップ で開いた位置がずれるので、合わせ直す
  if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView();
})();

// コードツアーの左の列は、いま読んでいるステップ（画面の上 3 分の 1 まで来た、最後の見出し）に色を付ける。
// 構成図では行に、ディレクトリ構成では番号（とそのファイルの行）に付く
(() => {
  const links = [...document.querySelectorAll(".tour-side a.map-row")];
  if (!links.length) return;
  const numbers = [...document.querySelectorAll(".tour-side .tour-num")];
  const headings = links.map((link) => document.getElementById(decodeURIComponent(link.hash.slice(1))));
  const mark = () => {
    const current = Math.max(headings.findLastIndex((heading) => heading.getBoundingClientRect().top < window.innerHeight / 3), 0);
    for (const link of [...links, ...numbers]) {
      if (link.hash === links[current].hash) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    }
  };
  window.addEventListener("scroll", mark, { passive: true });
  mark();
})();
