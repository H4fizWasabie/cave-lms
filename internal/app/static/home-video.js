// The home page's demo video is a link to the video on YouTube, so it still works without scripts. Pressed, with scripts
// on, it turns into the player, so YouTube loads only after a press. A click with a modifier key keeps its link.
document.addEventListener("click", function (e) {
  var link = e.target.closest("a[data-embed]");
  if (!link || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  var frame = document.createElement("iframe");
  frame.className = "home-player";
  frame.src = link.dataset.embed + "?autoplay=1&rel=0";
  frame.title = link.getAttribute("aria-label");
  frame.allow = "autoplay; encrypted-media; picture-in-picture; fullscreen";
  frame.allowFullscreen = true;
  frame.referrerPolicy = "strict-origin-when-cross-origin";
  link.replaceWith(frame);
  frame.focus();
});
