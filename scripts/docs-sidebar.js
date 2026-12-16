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

// コードツアーのコードの、書き方の吹き出し。:= や nil などに、カーソルを当てる・キーボードで移す・押す（スマホ）と、意味が出る。
// 辞書は、ページの #tour-glossary（.tours/glossary.json から作る）。同じステップの中では、最初の 1 回だけ印を付ける
// （印が多いと読みにくく、キーボードで移る場所も増えすぎるため）。Esc で閉じる。吹き出しの上にカーソルを移しても、消えない
(() => {
  const data = document.getElementById("tour-glossary");
  if (!data) return;
  const glossary = JSON.parse(data.textContent);
  const texts = new WeakMap();
  const pop = Object.assign(document.createElement("div"), { id: "gloss-pop", className: "gloss-pop", hidden: true });
  pop.setAttribute("role", "tooltip");
  document.body.append(pop);

  let current = null;
  let timer = 0;
  const hide = () => {
    clearTimeout(timer);
    pop.hidden = true;
    current?.removeAttribute("aria-describedby");
    current = null;
  };
  const later = () => {
    clearTimeout(timer);
    timer = setTimeout(hide, 150);
  };
  const open = (target) => {
    clearTimeout(timer);
    if (current === target) return;
    current?.removeAttribute("aria-describedby");
    current = target;
    pop.innerHTML = texts.get(target);
    pop.hidden = false;
    target.setAttribute("aria-describedby", pop.id);
    const box = target.getBoundingClientRect();
    const width = pop.offsetWidth;
    const left = Math.max(8, Math.min(box.left, window.innerWidth - width - 8));
    const below = box.bottom + 6 + pop.offsetHeight <= window.innerHeight;
    pop.style.left = `${left}px`;
    pop.style.top = `${below ? box.bottom + 6 : box.top - 6 - pop.offsetHeight}px`;
  };

  // ステップごと（塊に分けたステップは、コードの枠が何個かある）。同じステップの中では、最初の 1 回だけ印を付ける
  for (const step of document.querySelectorAll(".tour-step")) {
    const language = step.querySelector(".tour-lang")?.textContent;
    const words = { ...glossary["共通"], ...glossary[language] };
    const seen = new Set();
    for (const token of step.querySelectorAll(".highlight code span")) {
      const word = token.textContent;
      if (token.firstElementChild || seen.has(word) || !Object.hasOwn(words, word)) continue;
      seen.add(word);
      texts.set(token, words[word]);
      token.classList.add("gloss");
      token.tabIndex = 0;
    }
  }

  const target = (event) => event.target.closest?.(".gloss");
  document.addEventListener("mouseover", (event) => {
    const token = target(event);
    if (token) open(token);
    else if (event.target.closest?.("#gloss-pop")) clearTimeout(timer);
  });
  document.addEventListener("mouseout", (event) => {
    if (target(event) || event.target.closest?.("#gloss-pop")) later();
  });
  document.addEventListener("focusin", (event) => {
    const token = target(event);
    if (token) open(token);
  });
  document.addEventListener("focusout", (event) => {
    if (target(event)) hide();
  });
  document.addEventListener("click", (event) => {
    const token = target(event);
    if (token) open(token);
    else if (!event.target.closest?.("#gloss-pop")) hide();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") hide();
  });
  window.addEventListener("scroll", hide, { passive: true });
  window.addEventListener("resize", hide);
})();

// コードツアーの実行例。例を選ぶと、コードの行の横に、そのときの値を出し、通らない所を薄くする。「実際に実行」は、本番の Try it を開く。
// 値は、ページの #tour-examples（.tours/*.tour と、テストのファイルから、scripts/build-docs.py が作る）
(() => {
  const data = document.getElementById("tour-examples");
  const steps = [...document.querySelectorAll(".tour-step")];
  if (!data || !steps.length) return;
  const { note, live, examples, steps: spec } = JSON.parse(data.textContent);
  const make = (tag, className, text) => Object.assign(document.createElement(tag), { className: className || "", textContent: text || "" });
  const chunkOf = (step, index) => steps[step].querySelectorAll(".tour-chunk")[index + 1]; // 0 番は、ファイル名の見出し

  // コードの中の、needle を含む最初の行の末尾に、値を足す
  const annotate = (code, needle, value, stop) => {
    const walker = document.createTreeWalker(code, NodeFilter.SHOW_TEXT);
    let line = "";
    let node;
    while ((node = walker.nextNode())) {
      if (node.parentElement.closest(".ex-val")) continue;
      const at = node.data.indexOf("\n");
      if (at < 0) {
        line += node.data;
        continue;
      }
      line += node.data.slice(0, at);
      if (line.includes(needle)) {
        const rest = node.splitText(at);
        rest.parentNode.insertBefore(make("span", stop ? "ex-val stop" : "ex-val", value), rest);
        return;
      }
      if (at + 1 < node.data.length) node.splitText(at + 1);
      line = "";
    }
    // 最後の行は、改行で終わらないことがある
    if (line.includes(needle)) code.append(make("span", stop ? "ex-val stop" : "ex-val", value));
  };

  const bar = make("div", "ex-bar");
  bar.append(make("strong", "", "例で追う"));
  for (const [key, label] of [...examples.map((e) => [e.key, e.label]), ["", "値を消す"]]) {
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
  bar.append(start, run, question);
  const tryIt = make("div");
  const panels = make("div");
  steps[0].before(bar, tryIt, panels);

  const close = () => {
    tryIt.replaceChildren();
    run.setAttribute("aria-expanded", "false");
  };
  run.addEventListener("click", () => {
    if (tryIt.firstChild) return close();
    const frame = make("iframe", "ex-live");
    frame.title = "Try it";
    frame.src = live.url;
    tryIt.append(make("p", "ex-note", live.note), frame);
    run.setAttribute("aria-expanded", "true");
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

  // 順に追う。実行される順に、塊を 1 つずつ進む。別のステップを呼ぶ塊は、呼び先を回ってから、戻ってきた塊をもう一度見せる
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
  bar.append(player);

  let selected = "";
  let stops = [];
  let at = 0;
  const title = (number) => steps[number - 1].querySelector("h2").firstChild.textContent.replace(/^\d+\.\s*/, "");
  // 止まる所の一覧。値が「通らない」で終わる行だけの塊（何も起きない所）と、値のない塊は、飛ばす
  const route = (example) => {
    const out = [];
    const walk = (number, outer) => {
      const stack = [...outer, number];
      spec[number - 1].chunks.forEach((chunk, i) => {
        const element = chunkOf(number - 1, i);
        if (element.classList.contains("ex-dim")) return;
        if (chunk.calls && example.reached.includes(chunk.calls)) {
          out.push({ element, stack, kind: "call", callee: chunk.calls });
          walk(chunk.calls, stack);
          out.push({ element, stack, kind: "back", callee: chunk.calls });
        } else if (chunk.values[example.key].some(([, value]) => !value.endsWith("通らない"))) {
          out.push({ element, stack, kind: "line" });
        }
      });
    };
    const called = new Set(spec.flatMap((step) => step.chunks.map((chunk) => chunk.calls)));
    for (const number of example.reached) if (!called.has(number)) walk(number, []);
    return out;
  };
  const unmark = () => {
    for (const node of document.querySelectorAll(".ex-idle, .ex-now, .ex-call")) node.classList.remove("ex-idle", "ex-now", "ex-call");
    for (const node of document.querySelectorAll(".ex-mark")) node.remove();
  };
  const go = (index) => {
    at = Math.min(stops.length - 1, Math.max(0, index));
    const { element, stack, kind, callee } = stops[at];
    unmark();
    for (const node of document.querySelectorAll(".tour-step .tour-chunk")) node.classList.add("ex-idle");
    element.classList.replace("ex-idle", "ex-now");
    if (kind !== "line") {
      if (kind === "call") element.classList.add("ex-call"); // 呼ぶ前は、まだ値がない
      const text = kind === "call" ? `→ ステップ ${callee}「${title(callee)}」に入る` : `← ステップ ${callee} から戻ってきた`;
      element.querySelector(".tour-chunk-text").append(make("p", "ex-mark", text));
    }
    count.textContent = `${at + 1} / ${stops.length}`;
    where.replaceChildren();
    stack.forEach((number, i) => {
      if (i) where.append(" › ");
      where.append(make(i === stack.length - 1 ? "b" : "span", "", `${number} ${title(number)}`));
    });
    prev.disabled = at === 0;
    next.disabled = at === stops.length - 1;
    const offset = bar.offsetHeight + (parseFloat(bar.style.top) || 0) + 16;
    const behavior = matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth";
    window.scrollTo({ top: element.getBoundingClientRect().top + window.scrollY - offset, behavior });
  };
  const finish = () => {
    unmark();
    player.hidden = true;
    start.hidden = false;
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
    finish();
    selected = key;
    for (const node of document.querySelectorAll(".ex-val, .ex-tag")) node.remove();
    for (const node of document.querySelectorAll(".ex-dim")) node.classList.remove("ex-dim");
    for (const button of bar.querySelectorAll("button[data-ex]")) button.setAttribute("aria-pressed", String(button.dataset.ex === key));
    close();
    const example = examples.find((e) => e.key === key);
    question.textContent = example?.question ? `${example.who}：「${example.question}」` : "";
    if (!example) return panels.replaceChildren();
    draw(example);
    steps.forEach((step, index) => {
      const { once, chunks } = spec[index];
      const skipped = !once && !example.reached.includes(index + 1);
      if (once || skipped) step.querySelector("h2").append(make("span", "ex-tag", once || "この例では通らない"));
      if (skipped) for (const node of step.querySelectorAll(".tour-text p, .tour-chunk")) node.classList.add("ex-dim");
      chunks.forEach((chunk, i) => {
        const element = chunkOf(index, i);
        if (chunk.skip.includes(key)) element.classList.add("ex-dim");
        const code = element.querySelector(".tour-chunk-code code");
        for (const [needle, value, stop] of chunk.values[key]) annotate(code, needle, value, stop);
      });
    });
  };
  bar.addEventListener("click", (event) => {
    const button = event.target.closest("button[data-ex]");
    if (button) show(button.dataset.ex);
  });

  // 帯は、ページのタブの下に貼り付ける（広い画面と狭い画面で、タブの位置が違う）
  const tabs = document.querySelector(".page-tabs");
  const place = () => {
    bar.style.top = tabs ? `${(parseFloat(getComputedStyle(tabs).top) || 0) + tabs.offsetHeight}px` : "0px";
  };
  window.addEventListener("resize", place);
  place();
  show(examples[0].key);
  // 上に例を足した分、#ステップ で開いた位置がずれるので、合わせ直す
  if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView();
})();
