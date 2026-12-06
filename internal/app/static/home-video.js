// The home page's demo video is a link to the video file, so it still works without scripts. Pressed, with scripts on,
// it turns into the player and plays. A click with a modifier key keeps its link.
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
