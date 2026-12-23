// コードツアーのステップと実行例。コードは、意味のまとまりごとに、日本語の見出しを付けて並んでいる。まとまりにカーソルを当てる（押す・キーボードで移る）と、
// 解説と「コードを上から読む」が出る（広い画面は右の欄、狭い画面はまとまりの下）。読みのある式には点線を引き、式か読みにカーソルを当てると、
// 両方に色が付く（CSS Custom Highlight API。ないブラウザーは、線と色を付けない）。例を選ぶと、解説にそのときの値を足し、通らないまとまりを薄くする。
// 「順に追う」は、実行される順に進む。本番で試すのは、API リファレンスの Try it（リンクで移る）。
// 値は、ページの #tour-examples（.tours/*.tour と、テストのファイルから、scripts/build-docs.py が作る）
(() => {
  // #tour-examples の形（build-docs.py の tour_examples が作る）
  type Example = { key: string; label: string; who: string; question: string; request: string; body: string; status: string; reached: number[]; returns: string[]; table: string[][] | null };
  type Chunk = { values: Record<string, [string, string][]>; skip: string[]; calls: number };
  type TourData = { note: string; live: { url: string; note: string }; examples: Example[]; steps: { once: string; chunks: Chunk[] }[] };
  type Group = { element: HTMLElement; view: View; index: number; code: HTMLElement; words: string[] };
  type View = { ez: HTMLElement; card: HTMLElement; number: number; active: Group | null; pinned: Group | null; ranges: (Range | null)[]; groups: Group[] };
  type Kind = "" | "call" | "back" | "line";
  type Stop = { group: Group; stack: number[]; kind: Kind; callee?: number };

  const data = document.getElementById("tour-examples");
  const steps = [...document.querySelectorAll<HTMLElement>(".tour-step")];
  if (!data || !steps.length) return;
  const { note, live, examples: [example], steps: spec } = JSON.parse(data.textContent!) as TourData; // 実行例は、ツアーに 1 つ
  const make = <K extends keyof HTMLElementTagNameMap>(tag: K, className?: string, text?: string) => Object.assign(document.createElement(tag), { className: className || "", textContent: text || "" });
  const wide = matchMedia("(min-width: 60em)"); // docs-site.css の、右の欄を出す幅と同じ
  const marks = window.Highlight && CSS.highlights ? { all: new Highlight(), now: new Highlight() } : null;
  if (marks) {
    CSS.highlights.set("ez-read", marks.all);
    CSS.highlights.set("ez-read-now", marks.now);
  }

  let mark: { group: Group | null; kind: Kind; text: string } = { group: null, kind: "", text: "" }; // 「順に追う」で、いま止まっている所

  // 読みの式が、コードのどこにあるかを、順に探す。空白の数は問わない（build-docs.py の reading_list と同じ）
  const rangesOf = ({ code, words }: Group) => {
    const nodes: [number, Text][] = [];
    const walker = document.createTreeWalker(code, NodeFilter.SHOW_TEXT);
    let text = "";
    let node: Text | null;
    while ((node = walker.nextNode() as Text | null)) {
      nodes.push([text.length, node]);
      text += node.data;
    }
    const point = (offset: number): [Text, number] => {
      const [start, found] = nodes.findLast(([begin]) => begin <= offset)!;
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
    const ez = step.querySelector<HTMLElement>(".ez")!;
    const card = make("aside", "ez-card");
    card.setAttribute("aria-live", "polite");
    const view = { ez, card, number, active: null, pinned: null, ranges: [] } as unknown as View;
    view.groups = [...ez.querySelectorAll<HTMLElement>(".ez-g")].map((element, index) => ({
      element, view, index,
      code: element.querySelector<HTMLElement>(".ez-code code")!,
      words: [...element.querySelectorAll(".ez-reads dt")].map((term) => term.textContent!),
    }));
    ez.classList.add("ez-js");
    return view;
  });

  // 解説の欄。上から、止まっている所の知らせ・まとまりの解説・例の値・コードの読み
  const render = (view: View) => {
    const group = view.active!;
    const title = make("p", "ez-title", `${group.index + 1}. ${group.element.querySelector(".ez-name")!.textContent}`);
    view.card.replaceChildren(title, ...group.element.querySelector(".ez-detail")!.cloneNode(true).childNodes);
    const stopped = mark.group === group;
    if (stopped && mark.text) title.after(make("p", "ex-mark", mark.text));
    if (stopped && mark.kind === "call") return; // 呼ぶ前は、まだ値がない
    if (group.element.classList.contains("ex-dim")) return title.after(make("p", "ex-mark off", "この例では通らない"));
    const values = spec[view.number].chunks[group.index].values[example.key];
    if (!values.length) return;
    const box = make("div", "ez-values");
    const asked = example.question ? `${example.who}が「${example.question}」と聞いたとき` : `${example.label}（${example.who}）`;
    box.append(make("p", "ez-label", spec[view.number].once ? "このアプリでの中身" : `例：${asked}`));
    const list = box.appendChild(make("dl"));
    for (const [needle, value] of values) {
      list.appendChild(make("dt")).append(make("code", "", needle));
      list.append(make("dd", "", value));
    }
    view.card.querySelector(".ez-reads")!.before(box);
  };
  // 解説の欄を置く場所。広い画面は右の列、狭い画面は今のまとまりの中
  const seat = (view: View) => {
    const home = wide.matches ? view.ez : view.active!.element;
    if (view.card.parentNode !== home) home.append(view.card);
  };
  const paint = () => {
    if (!marks) return;
    marks.all.clear();
    marks.now.clear();
    for (const view of views) for (const range of view.ranges) if (range) marks.all.add(range);
  };
  const activate = (group: Group) => {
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
  const point = (view: View, index: number) => {
    marks?.now.clear();
    for (const node of view.card.querySelectorAll(".now")) node.classList.remove("now");
    if (index < 0) return;
    if (view.ranges[index]) marks?.now.add(view.ranges[index]);
    const term = view.card.querySelectorAll<HTMLElement>(".ez-reads dt")[index];
    if (!term) return;
    const meaning = term.nextElementSibling as HTMLElement;
    term.classList.add("now");
    meaning.classList.add("now");
    const { card } = view;
    if (card.scrollHeight > card.clientHeight && (term.offsetTop < card.scrollTop || meaning.offsetTop + meaning.offsetHeight > card.scrollTop + card.clientHeight)) {
      card.scrollTop = term.offsetTop - 8;
    }
  };

  const bar = make("div", "ex-bar");
  bar.append(make("strong", "", "実行例"));
  // 本番で試すのは、API リファレンスのその操作の「Try it」。ここは、そこへのリンクだけ
  const tryLink = Object.assign(make("a", "ex-try", "API リファレンスで試す →"), { href: live.url, title: live.note });
  const question = make("span", "ex-q");
  const start = make("button", "ex-main", "▶ 順に追う");
  start.type = "button";
  bar.append(start, tryLink, question);
  // 左の列が出る広い画面では、帯と、送るもの・返るものを、左の列の 3 つ目の切り替え「実行例」に移し、
  // 「順に追う」の操作（前へ・次へ）だけを、本文の上の帯（dock）に出す
  const dock = make("div", "ex-bar ex-dock");
  const side = document.querySelector<HTMLElement>(".tour-side")!;
  const sideShown = matchMedia("(min-width: 76.25em)"); // docs-site.css の、左の列を出す幅と同じ
  const head = () => (sideShown.matches ? dock : bar); // 画面の上に貼り付く帯
  const tab = Object.assign(make("input"), { type: "radio", name: "tour-side", id: "tour-side-run" });
  const tabLabel = Object.assign(make("label", "", "実行例"), { htmlFor: tab.id, title: "実行例" });
  const pane = make("div", "ex-pane");
  pane.append(make("p", "tour-side-head", "実行例")); // 広い画面の見出し。帯の「実行例」は、CSS が隠す
  side.querySelector('label[for="tour-side-flow"]')!.after(tab, tabLabel);
  side.append(pane);
  const panels = make("div");
  steps[0].before(dock, panels);

  const panel = (title: string, lines: string[]) => {
    const box = make("div");
    box.append(make("h3", "", title), make("pre", "", lines.join("\n")));
    return box;
  };
  const draw = () => {
    const send = panel(`送るもの（${example.who}）`, [example.request, example.body].filter(Boolean) as string[]);
    const path = make("p", "ex-note ex-path", "通るステップ　");
    for (const number of example.reached) {
      const link = make("a", "", String(number));
      link.href = `#${steps[number - 1].querySelector("h2")!.id}`;
      path.append(link);
    }
    // 先に済むステップ（起動・予測を作る所）は、例では通らない。「順に追う」も、そのあとから始まる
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
      dock.after(panels);
      bar.append(player);
    }
  };
  seatExamples();

  let stops: Stop[] = [];
  let at = 0;
  const title = (number: number) => steps[number - 1].querySelector("h2")!.firstChild!.textContent!.replace(/^\d+\.\s*/, "");
  // 止まる所の一覧。値が「通らない」で終わる行だけのまとまり（何も起きない所）と、値のないまとまりは、飛ばす
  const route = () => {
    const out: Stop[] = [];
    const walk = (number: number, outer: number[]) => {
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
  const go = (index: number) => {
    at = Math.min(stops.length - 1, Math.max(0, index));
    const { group, stack, kind, callee } = stops[at];
    unmark();
    for (const view of views) {
      for (const other of view.groups) other.element.classList.add("ex-idle");
      view.pinned?.element.removeAttribute("data-pin");
      view.pinned = null;
    }
    group.element.classList.replace("ex-idle", "ex-now");
    const text = kind === "call" ? `→ ステップ ${callee}「${title(callee!)}」に入る` : kind === "back" ? `← ステップ ${callee} から戻ってきた` : "";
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
    stops = route();
    player.hidden = false;
    start.hidden = true;
    go(0);
    next.focus({ preventScroll: true });
  });
  prev.addEventListener("click", () => go(at - 1));
  next.addEventListener("click", () => go(at + 1));
  end.addEventListener("click", finish);
  document.addEventListener("keydown", (event) => {
    if (player.hidden || event.metaKey || event.ctrlKey || event.altKey || (event.target as Element).closest?.("input, textarea, select")) return;
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
      event.preventDefault();
      go(at + (event.key === "ArrowRight" ? 1 : -1));
    } else if (event.key === "Escape") finish();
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
        if (view.active !== group || (event.target as Element).closest(".ez-card")) return;
        point(view, view.ranges.findIndex((range) => range && [...range.getClientRects()].some((box) =>
          event.clientX >= box.left && event.clientX <= box.right && event.clientY >= box.top && event.clientY <= box.bottom)));
      });
      element.addEventListener("focus", () => element.matches(":focus-visible") && view.active !== group && activate(group));
      // 押すと固定する（もう一度押すと、外れる）。狭い画面では、欄が移っても、押したまとまりの位置を動かさない
      element.addEventListener("click", (event) => {
        if ((event.target as Element).closest(".ez-card, a, button")) return;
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
      const row = (event.target as Element).closest(".ez-reads dt, .ez-reads dd");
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
  const tabs = document.querySelector<HTMLElement>(".page-tabs");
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
  // 送るもの・返るものを出し、先に済むステップと、例が通らないまとまりに印を付ける
  draw();
  question.textContent = example.question ? `${example.who}：「${example.question}」` : "";
  steps.forEach((step, index) => {
    const { once, chunks } = spec[index];
    if (once) step.querySelector("h2")!.append(make("span", "ex-tag", once));
    chunks.forEach((chunk, i) => {
      if (chunk.skip.length) views[index].groups[i].element.classList.add("ex-dim");
    });
  });
  finish();
  // 上に例を足した分、#ステップ で開いた位置がずれるので、合わせ直す
  if (location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView();
})();

// コードツアーの左の列は、いま読んでいるステップ（画面の上 3 分の 1 まで来た、最後の見出し）に色を付ける。
// 構成図では行に、ディレクトリ構成では番号（とそのファイルの行）に付く
(() => {
  const links = [...document.querySelectorAll<HTMLAnchorElement>(".tour-side a.map-row")];
  if (!links.length) return;
  const numbers = [...document.querySelectorAll<HTMLAnchorElement>(".tour-side .tour-num")];
  const headings = links.map((link) => document.getElementById(decodeURIComponent(link.hash.slice(1))));
  const mark = () => {
    const current = Math.max(headings.findLastIndex((heading) => heading!.getBoundingClientRect().top < window.innerHeight / 3), 0);
    for (const link of [...links, ...numbers]) {
      if (link.hash === links[current].hash) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    }
  };
  window.addEventListener("scroll", mark, { passive: true });
  mark();
})();
