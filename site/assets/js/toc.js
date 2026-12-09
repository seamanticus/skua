// Highlights, in the navigation, the heading of the section being read.
(function () {
  var links = Array.prototype.slice.call(document.querySelectorAll(".docs-nav .toc a"));
  if (!links.length) return;
  var targets = links.map(function (a) { return document.getElementById(decodeURIComponent(a.hash.slice(1))); });
  var current = null;

  // Links are not in page order (commands are alphabetical): pick the heading nearest above the line.
  function update() {
    var line = innerHeight / 5, active = 0, best = -Infinity;
    targets.forEach(function (t, i) {
      if (!t) return;
      var top = t.getBoundingClientRect().top;
      if (top <= line && top > best) { best = top; active = i; }
    });
    if (links[active] === current) return;
    if (current) current.removeAttribute("aria-current");
    current = links[active];
    current.setAttribute("aria-current", "true");
  }

  var queued = false;
  addEventListener("scroll", function () {
    if (queued) return;
    queued = true;
    requestAnimationFrame(function () { queued = false; update(); });
  }, { passive: true });
  addEventListener("resize", update);
  update();
})();
