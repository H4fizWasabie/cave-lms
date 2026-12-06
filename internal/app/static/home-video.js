// The home page's demo videos. Each is a link to its video file, so it works without scripts, where every demo shows one under
// the other. With scripts the tabs appear and only the selected demo shows; switching pauses a playing one. Pressed, a link
// turns into the player and plays. A click with a modifier key keeps its link.
(function () {
  var list = document.querySelector("[role=tablist]");
  if (list) {
    var tabs = Array.prototype.slice.call(list.querySelectorAll("[role=tab]"));
    var select = function (tab, focus) {
      tabs.forEach(function (t) {
        var on = t === tab;
        t.setAttribute("aria-selected", on);
        t.tabIndex = on ? 0 : -1;
        var panel = document.getElementById(t.getAttribute("aria-controls"));
        panel.hidden = !on;
        if (!on) Array.prototype.forEach.call(panel.querySelectorAll("video"), function (v) { v.pause(); });
      });
      if (focus) tab.focus();
    };
    list.hidden = false;
    list.addEventListener("click", function (e) {
      var tab = e.target.closest("[role=tab]");
      if (tab) select(tab);
    });
    list.addEventListener("keydown", function (e) {
      var i = tabs.indexOf(document.activeElement), n = tabs.length;
      var to = { ArrowRight: (i + 1) % n, ArrowLeft: (i + n - 1) % n, Home: 0, End: n - 1 }[e.key];
      if (i < 0 || to === undefined) return;
      e.preventDefault();
      select(tabs[to], true);
    });
    select(tabs[0]);
  }
  document.addEventListener("click", function (e) {
    var link = e.target.closest("a[data-video]");
    if (!link || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    var video = document.createElement("video");
    video.className = "home-player";
    video.src = link.dataset.video;
    video.poster = link.querySelector("img").src;
    video.setAttribute("aria-label", link.getAttribute("aria-label"));
    video.controls = video.autoplay = video.playsInline = true;
    link.replaceWith(video);
    video.focus();
  });
})();
