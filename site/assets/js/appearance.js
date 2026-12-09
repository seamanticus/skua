// Theme, texture and font menus: arrow keys or hover preview, Enter or click keeps, Esc or clicking outside restores.
(function () {
  var root = document.documentElement;
  var dark = matchMedia("(prefers-color-scheme: dark)");
  var kinds = ["theme", "texture", "font"];
  var shortcuts = { t: "theme", x: "texture", f: "font" };
  var fallback = { theme: "system" };
  kinds.slice(1).forEach(function (k) { fallback[k] = document.getElementById("picker-" + k).dataset.default; });
  var open = null;

  function saved(kind) {
    try { return localStorage.getItem(kind) || fallback[kind]; } catch (e) { return fallback[kind]; }
  }

  function apply(kind, value) {
    if (kind === "theme") root.dataset.theme = value === "system" ? (dark.matches ? "catppuccin-mocha" : "flexoki-light") : value;
    else root.dataset[kind] = value;
  }

  function options(kind) {
    return Array.prototype.slice.call(document.querySelectorAll("#picker-" + kind + " [role=option]"));
  }

  function mark(kind) {
    var current = saved(kind);
    options(kind).forEach(function (o) { o.setAttribute("aria-selected", o.dataset.value === current); });
  }

  function show(kind) {
    if (open) close(true);
    open = kind;
    document.getElementById("picker-" + kind).hidden = false;
    document.querySelector("[data-picker=" + kind + "]").setAttribute("aria-expanded", "true");
    mark(kind);
    var opts = options(kind);
    (opts.filter(function (o) { return o.getAttribute("aria-selected") === "true"; })[0] || opts[0]).focus();
  }

  function close(restore) {
    if (!open) return;
    var kind = open;
    open = null;
    if (restore) apply(kind, saved(kind));
    document.getElementById("picker-" + kind).hidden = true;
    var button = document.querySelector("[data-picker=" + kind + "]");
    button.setAttribute("aria-expanded", "false");
    button.focus();
  }

  function keep(kind, value) {
    try { localStorage.setItem(kind, value); } catch (e) {}
    apply(kind, value);
    close(false);
  }

  document.querySelectorAll(".pick-button").forEach(function (b) {
    b.addEventListener("click", function () { open === b.dataset.picker ? close(true) : show(b.dataset.picker); });
  });

  kinds.forEach(function (kind) {
    options(kind).forEach(function (o) {
      o.addEventListener("focus", function () { apply(kind, o.dataset.value); });
      o.addEventListener("mouseenter", function () { o.focus(); });
      o.addEventListener("click", function () { keep(kind, o.dataset.value); });
    });
  });

  document.addEventListener("keydown", function (e) {
    if (open) {
      var opts = options(open), i = opts.indexOf(document.activeElement);
      if (e.key === "Escape") { close(true); e.preventDefault(); }
      else if (e.key === "ArrowDown") { opts[(i + 1) % opts.length].focus(); e.preventDefault(); }
      else if (e.key === "ArrowUp") { opts[(i - 1 + opts.length) % opts.length].focus(); e.preventDefault(); }
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey || /input|textarea|select/i.test(e.target.tagName)) return;
    if (shortcuts[e.key]) show(shortcuts[e.key]);
  });

  document.addEventListener("click", function (e) {
    if (open && !e.target.closest(".appearance")) close(true);
  });

  dark.addEventListener("change", function () { if (saved("theme") === "system") apply("theme", "system"); });
})();
