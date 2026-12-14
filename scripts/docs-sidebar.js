// 左のメニューは、細い帯（レール）に畳める。アプリの左の欄と同じで、畳んだ帯はどこを押しても開く。
// 畳んだかどうかは、ブラウザに覚えておく。見た目は docs-site.css（広い画面だけ。狭い画面は、テーマの引き出しのまま）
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

  const apply = (closed) => {
    root.classList.toggle("sidebar-closed", closed);
    button.title = closed ? "メニューを開く" : "メニューを畳む";
    button.setAttribute("aria-label", button.title);
    button.setAttribute("aria-expanded", String(!closed));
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

  sidebar.addEventListener("click", (event) => {
    const closed = root.classList.contains("sidebar-closed");
    if (!closed && !button.contains(event.target)) return;
    apply(!closed);
    try {
      localStorage.setItem(key, closed ? "open" : "closed");
    } catch {}
  });
})();
