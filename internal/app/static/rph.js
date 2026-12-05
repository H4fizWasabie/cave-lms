// The RPH prompt page: the DSKP picker opens its DSKP as soon as one is picked, and the counts of SPs picked, under each SK
// and by the Make button, follow the check boxes. Without JavaScript the Open button changes the DSKP, and the counts
// the page came with stay as they were sent.
(function () {
  var pick = document.querySelector("select[data-autosubmit]");
  if (pick) pick.addEventListener("change", function () { pick.form.submit(); });
  var form = document.querySelector("form[data-sk-picked]");
  var total = document.querySelector(".rph-count");
  if (!form || !total) return;
  form.addEventListener("change", function (e) {
    if (e.target.name !== "sp") return;
    var all = 0;
    form.querySelectorAll(".rph-sk").forEach(function (sk) {
      var n = sk.querySelectorAll("input[name=sp]:checked").length;
      sk.querySelector(".rph-n").textContent = n ? form.dataset.skPicked.replace("%d", n) : "";
      all += n;
    });
    total.textContent = (all === 1 ? total.dataset.single : total.dataset.plural).replace("%d", all);
  });
})();
