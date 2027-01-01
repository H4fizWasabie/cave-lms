// ADAM 6M's day marks and report pages work without this script. It shows the buttons that need it, fills the day form
// (Save still saves) and keeps the count of marked pupils true while filling it. data-print is in forms.js.
(function () {
  document.querySelectorAll("[data-js]").forEach(function (el) { el.hidden = false; });
  var rows = document.querySelectorAll(".pupil-marks li"), count = document.querySelector("[data-count]");
  function recount() {
    if (count) count.textContent = count.dataset.count.replace("{n}", document.querySelectorAll(".pupil-seg input:checked").length);
  }
  document.addEventListener("change", function (e) { if (e.target.closest(".pupil-seg")) recount(); });
  var rest = document.querySelector("[data-mark-rest]");
  if (rest) rest.addEventListener("click", function () {
    rows.forEach(function (li) {
      if (!li.querySelector("input:checked")) li.querySelector("input[value=on_day]").checked = true;
    });
    recount();
  });
})();
