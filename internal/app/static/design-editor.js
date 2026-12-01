// The Certificate Design editor. The page shows the artwork with a box for each detail (.de-box); a box is dragged, or
// moved with the arrow keys (1 mm, Shift 5 mm) when focused, and only writes the detail's x and y fields, in mm to the
// nearest half. Changing any field of the form (on, size, width, font, bold, colour, the dates' language) lays the boxes
// out again, so the preview follows the form. Without this script the typed fields still save as they are.
(function () {
  var W = 210, H = 297, MM = 100 / W; // the page in mm; a mm in cqw, the preview's width being 100cqw
  document.querySelectorAll(".de").forEach(function (de) {
    var form = de.closest("form"), page = de.querySelector(".de-page");
    if (!form) return;
    function field(box, name) { return form.elements[box.dataset.detail + "_" + name]; }
    function num(input, fallback) { var v = parseFloat(input && input.value); return isNaN(v) ? fallback : v; }
    function layout(box) {
      var x = num(field(box, "x"), +box.dataset.x), y = num(field(box, "y"), +box.dataset.y), size = num(field(box, "size"), +box.dataset.size);
      box.hidden = !field(box, "on").checked;
      box.dataset.x = x;
      box.dataset.y = y;
      box.style.left = x / W * 100 + "%";
      box.style.top = y / H * 100 + "%";
      if ("image" in box.dataset) {
        box.style.width = size * MM + "cqw";
        return;
      }
      box.style.width = num(field(box, "width"), 100) * MM + "cqw";
      box.style.fontSize = size * 25.4 / 72 * MM + "cqw";
      box.style.color = field(box, "color").value;
      box.classList.toggle("de-sans", field(box, "font").value === "sans");
      box.classList.toggle("de-serif", field(box, "font").value !== "sans");
      box.classList.toggle("de-bold", field(box, "bold").checked);
      var text = box.firstElementChild, language = form.elements.date_language;
      text.textContent = box.dataset[language ? language.value : "ms"] || text.textContent;
      text.style.fontSize = ""; // a long detail shrinks to fit the box's width, as the print does
      if (!("wrap" in box.dataset) && box.clientWidth && text.offsetWidth > box.clientWidth) text.style.fontSize = 100 * box.clientWidth / text.offsetWidth + "%";
    }
    function layoutAll() { de.querySelectorAll(".de-box").forEach(layout); }
    function place(box, x, y) {
      var round = function (v, max) { return Math.min(max, Math.max(0, Math.round(v * 2) / 2)); };
      field(box, "x").value = round(x, W);
      field(box, "y").value = round(y, H);
      layout(box);
    }
    layoutAll();
    if (document.fonts) document.fonts.ready.then(layoutAll);
    form.addEventListener("input", layoutAll);
    form.addEventListener("change", layoutAll);

    var drag = null;
    page.addEventListener("pointerdown", function (e) {
      var box = e.target.closest(".de-box");
      if (!box || e.button) return;
      var r = page.getBoundingClientRect();
      drag = { box: box, dx: num(field(box, "x"), 0) - (e.clientX - r.left) / r.width * W, dy: num(field(box, "y"), 0) - (e.clientY - r.top) / r.height * H };
      box.classList.add("is-dragging");
      box.setPointerCapture(e.pointerId);
      box.focus();
      e.preventDefault();
    });
    page.addEventListener("pointermove", function (e) {
      if (!drag) return;
      var r = page.getBoundingClientRect();
      place(drag.box, (e.clientX - r.left) / r.width * W + drag.dx, (e.clientY - r.top) / r.height * H + drag.dy);
    });
    function drop() {
      if (drag) drag.box.classList.remove("is-dragging");
      drag = null;
    }
    page.addEventListener("pointerup", drop);
    page.addEventListener("pointercancel", drop);
    page.addEventListener("keydown", function (e) {
      var box = e.target.closest(".de-box"), step = e.shiftKey ? 5 : 1;
      var move = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[e.key];
      if (!box || !move) return;
      e.preventDefault();
      place(box, num(field(box, "x"), 0) + move[0], num(field(box, "y"), 0) + move[1]);
    });
  });
})();
