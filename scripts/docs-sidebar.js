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
