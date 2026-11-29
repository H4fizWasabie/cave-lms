/* Cave's chart library. It draws a Dashboard from the column choices and blocks Cave wrote into
   index.html and the rows in data.json: summary cards, a line chart by month or day, bar and donut charts, a heatmap,
   a table, and a filter bar. It needs no other library and loads nothing from other websites.
   Every column name and cell is escaped before it reaches the page, so a cell shows as text. */
(function () {
  'use strict';

  // The rules every Theme shares; a Theme sets the colours, corners and shadows through these variables.
  var CSS = [
    '*,*::before,*::after{box-sizing:border-box}',
    'body{margin:0;min-height:100vh;background:var(--bg);color:var(--ink);font:15px/1.5 Inter,ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,Arial,sans-serif}',
    'main{max-width:76rem;margin:0 auto;padding:1.6rem 1.4rem 1rem}',
    'h1,h2{margin:0;line-height:1.2;font-weight:600}',
    'select{font:inherit;padding:.35rem .5rem;border:1px solid var(--line);border-radius:6px;background:var(--solid);color:inherit;max-width:11rem}',
    '.dh{display:flex;flex-wrap:wrap;gap:1rem 2rem;justify-content:space-between;align-items:flex-end;margin-bottom:1rem;padding:1.1rem 1.3rem;background:var(--head);border:1px solid var(--line);border-radius:var(--r);box-shadow:var(--shadow)}',
    '.dh h1{font-size:1.6rem;letter-spacing:-.015em;color:var(--num)}',
    '.dh p{color:var(--muted);font-size:.88rem;margin:.2rem 0 0}',
    '.df{display:flex;flex-wrap:wrap;gap:.6rem .9rem}',
    '.df label{display:grid;gap:.2rem;font-size:.78rem;font-weight:600;color:var(--muted)}',
    '.dcards{display:grid;grid-template-columns:var(--cols,1fr);gap:.8rem;margin-bottom:.8rem}',
    '.dcard,.dpanel{background:var(--card);border:1px solid var(--line);border-radius:var(--r);box-shadow:var(--shadow);min-width:0}',
    '.dcard{position:relative;padding:.95rem 1.1rem;display:grid;gap:.2rem;overflow:hidden}',
    '.dcard::before{content:"";position:absolute;left:0;top:.9rem;bottom:.9rem;width:3px;border-radius:0 3px 3px 0;background:var(--kpi)}',
    '.dcard span{font-size:.8rem;color:var(--muted);font-weight:600}',
    '.dcard strong{overflow-wrap:anywhere;font-size:1.6rem;font-weight:600;color:var(--num);font-variant-numeric:tabular-nums;letter-spacing:-.02em}',
    '.dcard:first-child strong{font-size:2.2rem}',
    '.dcard.is-pos strong{color:var(--pos)}.dcard.is-neg strong{color:var(--neg)}',
    '.dicon{position:absolute;top:.85rem;right:.95rem;width:1.25rem;height:1.25rem;color:var(--icon);fill:none;stroke:currentColor;stroke-width:1.6;stroke-linecap:round;stroke-linejoin:round}.dicon+span{padding-right:1.7rem}',
    '.dgrid{display:grid;grid-template-columns:1fr 1fr;gap:.8rem}',
    '.dpanel{padding:1rem 1.15rem}',
    '.dpanel.wide{grid-column:1/-1}',
    '.dpanel h2{font-size:.98rem;margin-bottom:.7rem;color:var(--ink)}',
    '.dpanel .dfind{margin:-.5rem 0 .7rem;font-size:.84rem;color:var(--muted)}',
    '.dchart{width:100%;height:auto}.dchart text{font-size:11px;fill:var(--axis)}.dchart .grid{stroke:var(--grid)}',
    '.dlegend{display:flex;flex-wrap:wrap;gap:.3rem 1rem;font-size:.82rem;color:var(--muted);margin:-.3rem 0 .5rem}',
    '.dlegend span,.ddonut li{display:flex;align-items:center;gap:.4rem}',
    '.dlegend i,.ddonut i{width:.7rem;height:.7rem;border-radius:3px;display:inline-block;flex-shrink:0}',
    '.dbars{list-style:none;margin:0;padding:0;display:grid;gap:.55rem}',
    '.dbars li{display:grid;grid-template-columns:minmax(6rem,9rem) 1fr 4rem;gap:.7rem;align-items:center;font-size:.86rem}',
    '.dbar-k{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}',
    '.dbar-t{height:.8rem;background:var(--track);border-radius:99px;overflow:hidden}',
    '.dbar-t span{display:block;height:100%;border-radius:99px}',
    '.dbar-t.split{display:flex}.dbar-t.split span{border-radius:0}',
    '.dbar-v{text-align:right;font-variant-numeric:tabular-nums;color:var(--ink);font-weight:600}',
    // A vertical bar: each column's area is a fixed height, its bar a share of it with the value on top.
    '.dcols{display:flex;gap:.5rem;font-size:.8rem}.dcol{flex:1;min-width:0;display:grid;justify-items:center;gap:.35rem}',
    '.dcol-a{width:100%;height:11rem;padding-top:1.3rem;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;border-bottom:1px solid var(--line)}',
    '.dcol-v{font-variant-numeric:tabular-nums;color:var(--ink);font-weight:600;white-space:nowrap}',
    '.dcol-t{width:min(100%,3rem);display:flex;flex-direction:column-reverse;border-radius:6px 6px 0 0;overflow:hidden}.dcol-t span{display:block;width:100%}',
    '.dcol-k{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:var(--muted)}',
    '.ddonut{display:flex;gap:1.2rem;align-items:center}.ddonut svg{width:9.5rem;flex-shrink:0}',
    '.ddonut .dtot{font-size:19px;font-weight:600;fill:var(--num)}',
    '.ddonut ul{list-style:none;margin:0;padding:0;display:grid;gap:.4rem;font-size:.86rem;flex:1}',
    '.ddonut li span{margin-left:auto;color:var(--muted);font-variant-numeric:tabular-nums}',
    '.dcsv{display:block;margin:-.3rem 0 .6rem auto;font:inherit;font-size:.78rem;color:var(--muted);background:none;border:1px solid var(--line);border-radius:6px;padding:.2rem .6rem;cursor:pointer}',
    '.dtable{overflow-x:auto}.dtable table{width:100%;border-collapse:collapse;font-size:.86rem}',
    '.dtable th{text-align:left;font-size:.74rem;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);padding:.45rem .6rem;border-bottom:1px solid var(--line);white-space:nowrap}',
    '.dtable td{padding:.5rem .6rem;border-bottom:1px solid var(--soft);white-space:nowrap}',
    '.dtable .num{text-align:right;font-variant-numeric:tabular-nums}',
    '.dheat{overflow-x:auto;overflow-y:hidden}.dheat table{border-collapse:separate;border-spacing:3px;font-size:.84rem;margin:-3px}',
    '.dheat th{font-weight:600;color:var(--muted);padding:.2rem .5rem;white-space:nowrap;max-width:9rem;overflow:hidden;text-overflow:ellipsis}.dheat thead th{font-size:.76rem;text-align:center}.dheat tbody th{text-align:left}',
    '.dheat td{min-width:3.4rem;padding:.45rem .5rem;text-align:center;border-radius:4px;background:var(--track);box-shadow:inset 0 0 0 1px var(--soft);font-variant-numeric:tabular-nums;font-weight:600;-webkit-print-color-adjust:exact;print-color-adjust:exact}',
    '.dnone{color:var(--muted);font-size:.88rem;padding:1rem 0;text-align:center}',
    '.dcard strong.dnone{font-size:.88rem;font-weight:400;padding:0;text-align:left}',
    '@media (max-width:640px){main{padding:1.1rem .9rem .6rem}.dh h1{font-size:1.3rem}.df{width:100%}.df label{flex:1 1 8rem}' +
      '.df select{max-width:none;width:100%}.dcards{grid-template-columns:1fr 1fr;gap:.6rem}.dcard:first-child,.dcard:last-child:nth-child(even){grid-column:span 2}.dcard strong{font-size:1.25rem}.dcard:first-child strong{font-size:1.7rem}' +
      '.dgrid{grid-template-columns:1fr}.dbars li{grid-template-columns:6.5rem 1fr 3.4rem}.ddonut svg{width:7.5rem}}',
    // Printed on white whatever the Theme, without the filter bar: a dark Theme's text, lines and tracks turn dark.
    '@media print{:root{--bg:#fff;--card:#fff;--head:#fff;--ink:#111;--num:#111;--muted:#444;--axis:#555;--line:#ccc;--soft:#e6e6e6;--grid:#e6e6e6;--track:#ececec;--icon:#555;--shadow:none}' +
      'main{max-width:none;padding:0}.df,.dcsv{display:none}.dh,.dcard,.dpanel{background:#fff!important;-webkit-backdrop-filter:none!important;backdrop-filter:none!important;break-inside:avoid}}'
  ].join('\n');

  // The five Themes, from the client's specs: CSS variables, an extra rule or two, and the colours charts are
  // drawn in. bar and top colour a bar chart, top marking its largest group; stack colours the parts of a split
  // bar; line and point a line of one series, area the shade under it, stroke and dot its width and its points'
  // radius; series a line split into several; heat a heatmap's scale, from its empty to its largest cell.
  var THEMES = {
    corporate: {
      vars: { bg: '#F6F8FB', card: '#FFFFFF', solid: '#FFFFFF', head: '#FFFFFF', ink: '#13263B', num: '#0E2A47', muted: '#5E6E80', axis: '#7A8899',
        line: '#E3E8EF', soft: '#EEF1F5', grid: '#EDF0F4', track: '#EEF1F5', r: '12px', kpi: '#C89B3C', pos: '#2E8B6F', neg: '#C2553F', icon: '#5B7FA6',
        shadow: '0 1px 2px rgba(14,42,71,.05),0 6px 16px -8px rgba(14,42,71,.10)' },
      bar: '#0E2A47', top: '#C89B3C', line: '#0E2A47', point: '#C89B3C', area: 0.08, stroke: 2.5, dot: 3.5,
      donut: ['#0E2A47', '#C89B3C', '#5B7FA6', '#E2C88F', '#9AA9BA', '#2E8B6F', '#C7CED8'],
      stack: ['#2E8B6F', '#C89B3C', '#D9725B', '#5B7FA6', '#9AA9BA'],
      series: ['#0E2A47', '#C89B3C', '#2E8B6F', '#D9725B', '#5B7FA6', '#9AA9BA'],
      heat: ['#FFFFFF', '#0E2A47']
    },
    midnight: {
      vars: { bg: '#081726', card: '#10263B', solid: '#10263B', head: '#06111E', ink: '#F5F7FA', num: '#F5F7FA', muted: '#A8BACB', axis: '#8DA2B6',
        line: 'rgba(255,255,255,.09)', soft: 'rgba(255,255,255,.05)', grid: 'rgba(255,255,255,.07)', track: 'rgba(255,255,255,.07)', r: '12px',
        kpi: '#D4AA55', pos: '#48A98A', neg: '#D97979', icon: '#D4AA55', shadow: 'inset 0 1px 0 rgba(255,255,255,.04),0 12px 28px -14px rgba(0,0,0,.6)' },
      css: ':root{color-scheme:dark}',
      bar: '#3D7CC9', top: '#D4AA55', line: '#56B4E3', point: '#D4AA55', area: 0.12, stroke: 2.5, dot: 3.5,
      donut: ['#D4AA55', '#3D7CC9', '#56B4E3', '#48A98A', '#8FA3B8', '#D97979', '#5A6B80'],
      stack: ['#48A98A', '#D4AA55', '#D97979', '#56B4E3', '#8FA3B8'],
      series: ['#56B4E3', '#D4AA55', '#48A98A', '#D97979', '#8FA3B8', '#3D7CC9'],
      heat: ['#14304F', '#1B7F77']
    },
    minimal: {
      vars: { bg: '#FFFFFF', card: '#FFFFFF', solid: '#FFFFFF', head: '#FFFFFF', ink: '#20252B', num: '#20252B', muted: '#68737D', axis: '#8A939C',
        line: '#E5E9ED', soft: '#F0F2F4', grid: '#F0F2F4', track: '#F1F3F5', r: '6px', kpi: 'transparent', pos: '#2F7D5B', neg: '#B5473A', icon: '#8A939C', shadow: 'none' },
      css: '.dh{border:0;border-bottom:1px solid var(--line);border-radius:0;padding:0 0 1.1rem;margin-bottom:1.2rem}' +
        '.dcard span{text-transform:uppercase;letter-spacing:.06em;font-size:.72rem}.dcard:first-child strong{color:#3569A8}.dgrid,.dcards{gap:1rem}',
      bar: '#3569A8', top: '#3569A8', line: '#3569A8', point: '#3569A8', area: 0, stroke: 1.75, dot: 3,
      donut: ['#3569A8', '#A9C0DD', '#68737D', '#C9D0D7', '#2A9D8F', '#D9A03F', '#E5E9ED'],
      stack: ['#3569A8', '#2A9D8F', '#D9A03F', '#9AA5B1', '#C9D0D7'],
      series: ['#3569A8', '#2A9D8F', '#D9A03F', '#68737D', '#9AA5B1', '#B5473A'],
      heat: ['#FFFFFF', '#3569A8']
    },
    glass: {
      vars: { bg: 'linear-gradient(140deg,#132B54 0%,#3859A6 55%,#6C5AA8 100%) fixed', card: 'rgba(255,255,255,.09)', solid: '#22417A', head: 'rgba(255,255,255,.07)',
        ink: '#FFFFFF', num: '#FFFFFF', muted: 'rgba(255,255,255,.76)', axis: 'rgba(255,255,255,.68)', line: 'rgba(255,255,255,.18)', soft: 'rgba(255,255,255,.10)',
        grid: 'rgba(255,255,255,.12)', track: 'rgba(255,255,255,.12)', r: '16px', kpi: '#57C8E8', pos: '#7FE0C0', neg: '#FFA3A3', icon: '#57C8E8',
        shadow: 'inset 0 1px 0 rgba(255,255,255,.12),0 14px 34px -14px rgba(10,18,48,.5)' },
      // Blur where the browser has it; elsewhere solid panels, so text never sits on the bare gradient.
      css: ':root{color-scheme:dark}.dh,.dcard,.dpanel{-webkit-backdrop-filter:blur(14px) saturate(140%);backdrop-filter:blur(14px) saturate(140%)}' +
        '@supports not ((backdrop-filter:blur(1px)) or (-webkit-backdrop-filter:blur(1px))){.dh,.dcard,.dpanel{background:rgba(26,50,98,.94)}}',
      bar: 'linear-gradient(90deg,#3E8EE0,#57C8E8)', top: 'linear-gradient(90deg,#3E8EE0,#57C8E8)', line: '#57C8E8', point: '#D8F5FF', area: 0.14, stroke: 2.5, dot: 3.5,
      donut: ['#57C8E8', '#A69DF2', '#D4AA55', '#7FE0C0', '#F2A7C9', '#8FA8E8', '#6C7AA8'],
      stack: ['#3CC6B5', '#A69DF2', '#D4AA55', '#57C8E8', '#F2A7C9'],
      series: ['#57C8E8', '#A69DF2', '#D4AA55', '#7FE0C0', '#F2A7C9', '#FFA3A3'],
      heat: ['#1A3262', '#57C8E8']
    },
    storytelling: {
      vars: { bg: '#FAFBFC', card: '#FFFFFF', solid: '#FFFFFF', head: '#FAFBFC', ink: '#18324A', num: '#18324A', muted: '#5A6E82', axis: '#7D8E9F',
        line: '#E4E9EF', soft: '#EEF2F6', grid: '#EEF2F6', track: '#EEF2F6', r: '14px', kpi: '#3478C0', pos: '#14907F', neg: '#C9562F', icon: '#3478C0',
        shadow: '0 1px 2px rgba(24,50,74,.04)' },
      // Each card in its own colour, and the finding a chart's computed one-line insight, set off under its name.
      css: '.dh{border:0;border-bottom:1px solid var(--line);border-radius:0;box-shadow:none;padding:0 0 1.1rem}' +
        '.dcard:nth-child(4n+2){--kpi:#18A999}.dcard:nth-child(4n+3){--kpi:#E89A45}.dcard:nth-child(4n+4){--kpi:#8267C7}.dcard::before{top:0;bottom:auto;left:0;right:0;width:auto;height:3px;border-radius:0}' +
        '.dpanel .dfind{margin:-.3rem 0 .8rem;padding:.45rem .7rem;border-left:3px solid #3478C0;border-radius:0 6px 6px 0;background:#EEF4FB;color:#18324A;font-weight:500}',
      bar: '#3478C0', top: '#3478C0', line: '#3478C0', point: '#E89A45', area: 0.08, stroke: 2.5, dot: 3.5,
      donut: ['#3478C0', '#E89A45', '#18A999', '#8267C7', '#A8B6C4', '#C9D3DD', '#5A6E82'],
      stack: ['#18A999', '#E89A45', '#8267C7', '#3478C0', '#A8B6C4'],
      series: ['#3478C0', '#E89A45', '#18A999', '#8267C7', '#A8B6C4', '#C9562F'],
      heat: ['#FFFFFF', '#3478C0']
    }
  };
  // FONTS is Inter's @font-face rules, which Cave writes in when it serves this file (lab.ChartScript).
  var FONTS = '';
  // themeOf is the Dashboard's Theme, Corporate Executive when it names none Cave knows.
  function themeOf(key) { return THEMES[key] || THEMES.corporate; }
  // themeCSS is the stylesheet for a Theme: its variables, the shared rules, then its own.
  function themeCSS(t) {
    return FONTS + ':root{' + Object.keys(t.vars).map(function (k) { return '--' + k + ':' + t.vars[k]; }).join(';') + '}\n' + CSS + '\n' + (t.css || '');
  }

  // The outline icons a card may show, as paths on a 24 by 24 grid, stroked in the Theme's icon colour.
  var ICONS = {
    people: 'M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 6.5M18 14a6.5 6.5 0 0 1 3.5 6',
    money: 'M3 6h18v12H3zM12 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6.5 9.5v.01M17.5 14.5v.01',
    box: 'M12 3l8 4.5v9L12 21l-8-4.5v-9zM4 7.5l8 4.5 8-4.5M12 12v9',
    calendar: 'M4 6h16v14H4zM4 10h16M8 3v5M16 3v5',
    check: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM8 12.5l2.5 2.5L16 9.5',
    alert: 'M12 3.5L2.5 20h19zM12 10v4.5M12 17.5v.01',
    'chart-up': 'M3 3v18h18M7 15l4-4 3 3 6-6M15 8h5v5',
    tag: 'M3 12V4h8l10 10-8 8zM7.5 8v.01',
    clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2',
    building: 'M5 21V4h10v17M15 9h4v12M3 21h18M8 8h4M8 12h4M8 16h4',
    cart: 'M3 4h2l2.5 11h11L21 7H6.5M9 20v.01M18 20v.01',
    star: 'M12 3l2.7 5.6 6.1.9-4.4 4.3 1 6.1L12 17l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z'
  };

  var MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }
  function fmt(n, money) {
    var s = Math.abs(n) >= 100 || !money ? Math.round(n).toLocaleString('en-MY')
      : n.toLocaleString('en-MY', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
    return money ? (n < 0 ? '-RM' + s.replace('-', '') : 'RM' + s) : s;
  }
  function short(n, money) {
    var a = Math.abs(n), s = a >= 1e6 ? (a / 1e6).toFixed(1) + 'm' : a >= 1e3 ? (a / 1e3).toFixed(a >= 1e4 ? 0 : 1) + 'k' : String(Math.round(a));
    return (n < 0 ? '-' : '') + (money ? 'RM' : '') + s;
  }
  function dmy(iso) { var p = String(iso).split('-'); return +p[2] + ' ' + MONTHS[+p[1] - 1] + ' ' + p[0]; }
  function monthName(ym) { return MONTHS[+ym.slice(5) - 1] + ' ' + ym.slice(0, 4); }
  function nice(v) { if (!v) return 1; var p = Math.pow(10, Math.floor(Math.log10(v))), f = v / p; return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * p; }
  // seriesColour is the colour for the i-th value s from a Theme's list; Masuk and Keluar always show as its positive and negative.
  function seriesColour(t, list, s, i) { return { masuk: t.vars.pos, keluar: t.vars.neg }[String(s).toLowerCase()] || list[i % list.length]; }

  // mix is the colour t of the way (0 to 1) from #RRGGBB a to b.
  function mix(a, b, t) {
    return '#' + [1, 3, 5].map(function (i) {
      var x = parseInt(a.substr(i, 2), 16), y = parseInt(b.substr(i, 2), 16);
      return ('0' + Math.round(x + (y - x) * t).toString(16).toUpperCase()).slice(-2);
    }).join('');
  }
  // inkOn is a label colour readable on #RRGGBB c: white on a dark shade, dark ink on a light one.
  function inkOn(c) {
    var l = [1, 3, 5].map(function (i) { var x = parseInt(c.substr(i, 2), 16) / 255; return x <= 0.04045 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4); });
    return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2] > 0.2 ? '#13263B' : '#FFFFFF';
  }

  function dayName(iso) { return +iso.slice(8) + ' ' + MONTHS[+iso.slice(5, 7) - 1]; }

  // The computing functions: pure, so charts_test.js checks them in node. A block is in the shape a Dashboard
  // stores (value, split, filter, top); rows are objects keyed by column name.

  function num(x) { var n = +x; return x == null || x === '' || isNaN(n) ? null : n; }
  function blank(x) { return x == null || x === '' ? '(blank)' : x; }
  // valueOf is one number from rows: empty cells count as rows and are skipped in sums, averages and distinct counts.
  function valueOf(v, rows) {
    if (!v || v.agg === 'count') return rows.length;
    if (v.agg === 'distinct') { var seen = {}; rows.forEach(function (r) { if (r[v.col] != null && r[v.col] !== '') seen[r[v.col]] = 1; }); return Object.keys(seen).length; }
    var tot = 0, n = 0;
    rows.forEach(function (r) {
      var x;
      if (v.agg === 'calc') {
        var a = num(r[v.a]), b = num(r[v.b]);
        if (a == null || b == null || (v.op === '/' && !b)) return;
        x = v.op === '+' ? a + b : v.op === '-' ? a - b : v.op === '/' ? a / b : a * b;
      } else if ((x = num(r[v.col])) == null) return;
      tot += x; n++;
    });
    return v.agg === 'avg' || (v.agg === 'calc' && v.then === 'avg') ? (n ? tot / n : 0) : tot;
  }
  // where keeps the rows whose column holds one of the values: f is a block's filter, or a Template's [column, value].
  // A filter with its column picked and no value ticked yet keeps every row.
  function where(rows, f, cols) {
    if (f && !f.col) f = { col: f[0], vals: f.slice(1) };
    return f && f.vals.length && cols[f.col] ? rows.filter(function (r) { return f.vals.indexOf(String(blank(r[f.col]))) >= 0; }) : rows;
  }
  // scope is the rows a block draws: those its filter keeps, and with low, those at or below the level.
  function scope(b, rows, cols) {
    rows = where(where(rows, b.filter, cols), b.where, cols);
    var l = b.low;
    return l && cols[l[0]] && cols[l[1]] ? rows.filter(function (r) { return r[l[0]] != null && r[l[1]] != null && +r[l[0]] <= +r[l[1]]; }) : rows;
  }
  // noMatch is whether the block's filter keeps no row of the whole Dataset: it then says "No rows match".
  function noMatch(b, all, cols) { return !!b.filter && !scope(b, all, cols).length; }
  function cardValue(b, rows, cols) {
    return valueOf(b.value, scope(b, rows, cols)) - (b.minus ? valueOf(b.value, where(rows, b.minus, cols)) : 0);
  }
  // iconOf is the icon a card draws: the one it names, none for "none", and with none named (a card saved before
  // icons) the one its value suggests, as lab's WorkBlock.DefaultIcon: people for a count, money for a sum or
  // average of an RM column, tag for a distinct count, otherwise chart-up.
  function iconOf(b, cols) {
    if (b.icon === 'none') return '';
    if (ICONS[b.icon]) return b.icon;
    var v = b.value || {};
    return !v.agg || v.agg === 'count' ? 'people' : (v.agg === 'sum' || v.agg === 'avg') && cols[v.col] && cols[v.col].money ? 'money'
      : v.agg === 'distinct' ? 'tag' : 'chart-up';
  }
  // groups is [[key, value, rows]] by the column k, largest first; empty cells group as (blank).
  function groups(v, rows, k) {
    var g = {};
    rows.forEach(function (r) { var x = blank(r[k]); (g[x] = g[x] || []).push(r); });
    return Object.keys(g).map(function (x) { return [x, valueOf(v, g[x]), g[x]]; }).sort(function (a, c) { return c[1] - a[1]; });
  }
  // bars is a bar's groups, its top N or all, each with its split as [[value, number]] in name order.
  function bars(b, rows, cols) {
    var g = groups(b.value, scope(b, rows, cols), b.group);
    if (b.top) g = g.slice(0, b.top);
    return g.map(function (x) {
      return [x[0], x[1]].concat(b.split ? [groups(b.value, x[2], b.split).map(function (s) { return [s[0], s[1]]; }).sort(function (a, c) { return a[0] < c[0] ? -1 : 1; })] : []);
    });
  }
  // heat is a heatmap's rows (its groups, top N or all), columns (its split's groups in the rows kept, past the 10
  // largest folded into one Other) and cells[row][column], null where no row falls.
  function heat(b, rows, cols) {
    var g = groups(b.value, scope(b, rows, cols), b.group);
    if (b.top) g = g.slice(0, b.top);
    var keys = groups(b.value, [].concat.apply([], g.map(function (x) { return x[2]; })), b.split).map(function (x) { return x[0]; });
    var fold = keys.length > 10, across = fold ? keys.slice(0, 10).concat(['Other']) : keys;
    return { rows: g.map(function (x) { return x[0]; }), cols: across, cells: g.map(function (x) {
      var at = across.map(function () { return []; });
      x[2].forEach(function (r) { var i = keys.indexOf(String(blank(r[b.split]))); at[fold ? Math.min(i, 10) : i].push(r); });
      return at.map(function (rs) { return rs.length ? valueOf(b.value, rs) : null; });
    }) };
  }
  // slices is a donut's groups, past the top 6 folded into one Other.
  function slices(b, rows, cols) {
    var g = groups(b.value, scope(b, rows, cols), b.group).map(function (x) { return [x[0], x[1]]; }), n = b.slices == null ? 6 : b.slices;
    if (n && g.length > n + 1) { var rest = g.slice(n).reduce(function (a, x) { return a + x[1]; }, 0); g = g.slice(0, n).concat([['Other', rest]]); }
    return g;
  }
  // donutColour is the colour of a donut's slice i of n from palette: as the palette goes while it lasts, and Other,
  // the last slice when folded, keeps its last, neutral colour; past it, groups take its other colours again.
  function donutColour(palette, i, n, folded) {
    if (folded && i === n - 1) return palette[palette.length - 1];
    return n <= palette.length ? palette[i] : palette[i % (palette.length - 1)];
  }
  // timeline is a line's values by month or day, one series per split value; empty dates are left off the axis.
  function timeline(b, rows, cols) {
    var keys = [], buckets = {}, series = {};
    scope(b, rows, cols).forEach(function (r) {
      if (!r[b.x]) return;
      var k = b.by === 'day' ? String(r[b.x]) : String(r[b.x]).slice(0, 7), s = b.split && cols[b.split] ? blank(r[b.split]) : b.label;
      if (keys.indexOf(k) < 0) keys.push(k);
      buckets[s] = buckets[s] || {};
      (buckets[s][k] = buckets[s][k] || []).push(r);
    });
    Object.keys(buckets).forEach(function (s) { series[s] = {}; Object.keys(buckets[s]).forEach(function (k) { series[s][k] = valueOf(b.value, buckets[s][k]); }); });
    return { keys: keys.sort(), series: series };
  }
  // tableRows is a table's rows, newest or largest first by its sort column with empty cells last, cut to its limit.
  function tableRows(b, rows, cols) {
    var rs = scope(b, rows, cols).slice(), k = b.sort;
    if (k && cols[k]) rs.sort(function (a, c) { var x = a[k], y = c[k]; return x == null ? (y == null ? 0 : 1) : y == null ? -1 : x < y ? 1 : x > y ? -1 : 0; });
    return b.limit ? rs.slice(0, b.limit) : rs;
  }
  // csv is a table's Download CSV file: its columns by name, every row it scopes in its sort, not cut to its limit;
  // numbers raw, dates as YYYY-MM-DD, quoted per RFC 4180, with a BOM so Excel reads Malay text as UTF-8.
  function csv(b, rows, cols) {
    var keys = (b.cols || []).filter(function (k) { return cols[k]; });
    var cell = function (v) { v = String(v == null ? '' : v); return /[",\r\n]/.test(v) ? '"' + v.replace(/"/g, '""') + '"' : v; };
    var line = function (r) { return keys.map(function (k) { var v = r[k]; return cell(v != null && cols[k].type === 'date' ? String(v).slice(0, 10) : v); }).join(',') + '\r\n'; };
    return '﻿' + keys.map(function (k) { return cell(cols[k].name); }).join(',') + '\r\n' +
      tableRows(Object.assign({}, b, { limit: 0 }), rows, cols).map(line).join('');
  }
  // paused is whether the block names a column the Dataset lacks, or has of another type than the block needs
  // (as lab's WorkBlock.Missing); it is then left off the Dashboard.
  function paused(b, cols) {
    var v = b.value || {}, f = b.filter, need = [
      [v.agg === 'distinct' ? '' : 'number', v.col], ['number', v.a], ['number', v.b], ['date', b.x], ['text', b.split], ['text', b.group],
      ['', b.sort], ['text', f && f.col], ['text', b.where && b.where[0]], ['text', b.minus && b.minus[0]]];
    (b.cols || []).forEach(function (k) { need.push(['', k]); });
    (b.low || []).forEach(function (k) { need.push(['number', k]); });
    return need.some(function (n) { return n[1] && (!cols[n[1]] || (n[0] && cols[n[1]].type !== n[0])); });
  }

  // styledThemes are the Themes whose stylesheet this page has already written, by Theme key.
  var styledThemes = {};

  // byRole is the page's element for a part of a Dashboard, within root: a page of several sections has one of each per
  // section, found by data-role, and a page of one has them by id.
  function byRole(root, role) {
    return root === document ? document.getElementById(role) : root.querySelector('[data-role="' + role + '"]');
  }

  // drawDashboard draws dash's blocks and filter bar over data. root is the section to draw them in: the whole page for a
  // Dashboard, one section of CaveHost's page of several. A Theme's stylesheet goes in once, so sections share it.
  function drawDashboard(dash, data, root) {
    root = root || document;
    var theme = themeOf(dash.theme);
    if (!styledThemes[dash.theme]) { // a page of several sections writes its Theme's stylesheet once
      styledThemes[dash.theme] = true;
      var style = document.createElement('style');
      style.textContent = themeCSS(theme);
      document.head.appendChild(style);
    }

    var cols = dash.columns, blocks = dash.blocks || [], filters = dash.filters || [], state = {};
    // Blocks and the filter bar name columns, so one whose column the Dataset lacks is left off. The blocks are
    // copied, as the layout below sets wide on them.
    blocks = blocks.filter(function (b) { return !paused(b, cols); }).map(function (b) { return Object.assign({}, b); });
    filters = filters.filter(function (k) { return cols[k]; });
    // Each row by column name, its own key.
    var all = data.map(function (o) { var r = {}; Object.keys(cols).forEach(function (k) { r[k] = o[cols[k].name]; }); return r; });
    var dateKey = filters.filter(function (k) { return cols[k].type === 'date'; })[0];
    var months = [];
    if (dateKey) all.forEach(function (r) { var m = String(r[dateKey] || '').slice(0, 7); if (m && months.indexOf(m) < 0) months.push(m); });
    months.sort();

    byRole(root, 'count').textContent = data.length + (data.length === 1 ? ' row' : ' rows');
    var form = byRole(root, 'filters');
    form.innerHTML = filters.map(function (k) {
      if (cols[k].type === 'date') {
        var o = months.map(function (m) { return '<option value="' + esc(m) + '">' + esc(monthName(m)) + '</option>'; }).join('');
        return '<label>From <select data-f="from">' + o + '</select></label><label>To <select data-f="to">' + o + '</select></label>';
      }
      var vals = [];
      all.forEach(function (r) { if (r[k] != null && vals.indexOf(r[k]) < 0) vals.push(r[k]); });
      vals.sort();
      return '<label>' + esc(cols[k].name) + ' <select data-f="' + esc(k) + '"><option value="">All</option>' +
        vals.map(function (v) { return '<option value="' + esc(v) + '">' + esc(v) + '</option>'; }).join('') + '</select></label>';
    }).join('');
    if (!filters.length) form.hidden = true;
    var to = form.querySelector('[data-f="to"]');
    if (to) to.value = months[months.length - 1];
    form.addEventListener('change', function () {
      Array.prototype.forEach.call(form.querySelectorAll('select'), function (s) { state[s.getAttribute('data-f')] = s.value; });
      draw();
    });
    var cardsEl = byRole(root, 'cards'), chartsEl = byRole(root, 'charts');
    // One row of up to four cards, the first twice as wide, so the row ends flush with the charts below.
    // ponytail: a fifth card and on (General, one per Number column) wraps to a second row; cap or regrid if that shows up.
    // Five to eight cards sit in two even rows instead.
    var allCards = blocks.filter(function (b) { return b.kind === 'card'; }).length, cardCount = Math.min(4, allCards);
    if (allCards > 4) cardsEl.style.setProperty('--cols', 'repeat(' + Math.ceil(allCards / 2) + ',minmax(0,1fr))');
    else if (cardCount > 1) cardsEl.style.setProperty('--cols', 'minmax(0,2fr) repeat(' + (cardCount - 1) + ',minmax(0,1fr))');
    // Panels sit two to a row; a half-width panel with no half-width neighbour spans the row, so no gap is left.
    // A table is as wide as the Learner set it.
    var panels = blocks.filter(function (b) { return b.kind !== 'card'; });
    for (var i = 0; i < panels.length; i++) {
      if (panels[i].wide) continue;
      if (panels[i + 1] && !panels[i + 1].wide) i++;
      else panels[i].wide = true;
    }

    function rowsNow() {
      return all.filter(function (r) {
        for (var k in state) {
          if (!state[k]) continue;
          var m = String(r[dateKey] || '').slice(0, 7);
          if (k === 'from' ? m < state.from : k === 'to' ? m > state.to : String(r[k]) !== state[k]) return false;
        }
        return true;
      });
    }
    // money is whether a value shows as RM: a sum or average of an RM column, or a calculation on one, bar division.
    function money(v) {
      var m = function (k) { return !!(k && cols[k] && cols[k].money); };
      v = v || {};
      return v.agg === 'sum' || v.agg === 'avg' ? m(v.col) : v.agg === 'calc' && v.op !== '/' ? m(v.a) || m(v.b) : false;
    }
    // finding is the one thing the chart shows, written under its name: its peak, top group or largest share.
    function panel(b, inner, finding) {
      return '<article class="dpanel' + (b.wide ? ' wide' : '') + '"><h2>' + esc(b.label) + '</h2>' +
        (finding ? '<p class="dfind">' + esc(finding) + '</p>' : '') + inner + '</article>';
    }
    function empty(b) { return panel(b, '<p class="dnone">No rows match the filters</p>'); }

    function card(b, rows) {
      var k = iconOf(b, cols), icon = k ? '<svg class="dicon" data-icon="' + k + '" viewBox="0 0 24 24" aria-hidden="true"><path d="' + ICONS[k] + '"/></svg>' : '';
      if (noMatch(b, all, cols)) return '<div class="dcard">' + icon + '<span>' + esc(b.label) + '</span><strong class="dnone">No rows match</strong></div>';
      var v = cardValue(b, rows, cols);
      var cls = b.minus ? (v < 0 ? ' is-neg' : ' is-pos') : b.low && v > 0 ? ' is-neg' : '';
      return '<div class="dcard' + cls + '">' + icon + '<span>' + esc(b.label) + '</span><strong>' + fmt(v, money(b.value)) + '</strong></div>';
    }

    function line(b, rows) {
      var t = timeline(b, rows, cols), keys = t.keys, series = t.series, by = b.split && cols[b.split], m = money(b.value), day = b.by === 'day';
      var when = function (k) { return day ? dmy(k) : monthName(k); };
      if (!keys.length) return empty(b);
      var names = Object.keys(series).sort(), max = 0;
      var peak = null;
      names.forEach(function (s) { keys.forEach(function (k) { var v = series[s][k] || 0; if (!peak || v > peak[2]) peak = [s, k, v]; }); });
      max = nice(Math.max(0, peak[2]));
      var div = String(max)[0] === '2' ? 4 : 5;
      var W = Math.max(280, chartsEl.clientWidth - 40), H = W < 500 ? 190 : 240, L = 54, B = 26, T = 10, R = 22, w = W - L - R, h = H - B - T;
      var X = function (i) { return L + (keys.length === 1 ? w / 2 : i * w / (keys.length - 1)); }, Y = function (v) { return T + h - v / max * h; };
      var svg = '';
      for (var g = 0; g <= div; g++) {
        var v = max * g / div;
        svg += '<line x1="' + L + '" x2="' + (W - R) + '" y1="' + Y(v) + '" y2="' + Y(v) + '" class="grid"/><text x="' + (L - 8) + '" y="' + (Y(v) + 4) + '" text-anchor="end">' + short(v, m) + '</text>';
      }
      var step = Math.ceil(keys.length / Math.max(1, Math.floor(w / (day ? 52 : 48))));
      keys.forEach(function (k, i) { if (i % step === 0) svg += '<text x="' + X(i) + '" y="' + (H - 6) + '" text-anchor="middle">' + (day ? dayName(k) : MONTHS[+k.slice(5) - 1]) + '</text>'; });
      names.forEach(function (s, si) {
        var c = by ? seriesColour(theme, theme.series, s, si) : theme.line, dot = by ? c : theme.point;
        var pts = keys.map(function (k, i) { return X(i) + ',' + Y(series[s][k] || 0); }).join(' ');
        if (!by && theme.area) svg += '<polygon points="' + L + ',' + Y(0) + ' ' + pts + ' ' + X(keys.length - 1) + ',' + Y(0) + '" fill="' + c + '" opacity="' + theme.area + '"/>';
        svg += '<polyline points="' + pts + '" fill="none" stroke="' + c + '" stroke-width="' + theme.stroke + '" stroke-linejoin="round"/>';
        keys.forEach(function (k, i) { svg += '<circle cx="' + X(i) + '" cy="' + Y(series[s][k] || 0) + '" r="' + theme.dot + '" fill="' + dot + '"><title>' + esc(s) + ', ' + esc(when(k)) + ': ' + fmt(series[s][k] || 0, m) + '</title></circle>'; });
      });
      var legend = by ? '<p class="dlegend">' + names.map(function (s, si) { return '<span><i style="background:' + seriesColour(theme, theme.series, s, si) + '"></i>' + esc(s) + '</span>'; }).join('') + '</p>' : '';
      var finding = keys.length > 1 && peak[2] > 0 ? 'Peak: ' + (by ? peak[0] + ', ' : '') + when(peak[1]) + ', ' + short(peak[2], m) : '';
      return panel(b, legend + '<svg viewBox="0 0 ' + W + ' ' + H + '" class="dchart" role="img" aria-label="' + esc(b.label) + '">' + svg + '</svg>', finding);
    }

    function bar(b, rows) {
      var g = bars(b, rows, cols), m = money(b.value), split = b.split && cols[b.split], names = [];
      if (!g.length) return empty(b);
      if (split) g.forEach(function (x) { x[2].forEach(function (s) { if (names.indexOf(s[0]) < 0) names.push(s[0]); }); });
      names.sort();
      var max = g[0][1] || 1, colour = function (s) { return seriesColour(theme, theme.stack, s, names.indexOf(s)); };
      // The largest group, first, in the Theme's highlight colour when there is more than one.
      var track = function (x, i) {
        if (!split) return '<span class="dbar-t"><span style="width:' + Math.max(0, x[1] / max * 100).toFixed(1) + '%;background:' + (i === 0 && g.length > 1 ? theme.top : theme.bar) + '"></span></span>';
        return '<span class="dbar-t split">' + x[2].map(function (s) {
          return '<span style="width:' + Math.max(0, s[1] / max * 100).toFixed(1) + '%;background:' + colour(s[0]) + '" title="' + esc(s[0]) + ': ' + esc(fmt(s[1], m)) + '"></span>';
        }).join('') + '</span>';
      };
      var legend = split ? '<p class="dlegend">' + names.map(function (s) { return '<span><i style="background:' + colour(s) + '"></i>' + esc(s) + '</span>'; }).join('') + '</p>' : '';
      var finding = g.length > 1 && g[0][1] > 0 ? 'Top: ' + g[0][0] + ', ' + short(g[0][1], m) : '';
      // A vertical bar stands each group as a column, its split stacked from the bottom, scaled to the tallest;
      // a long name is cut short under the axis, whole on hover.
      if (b.dir === 'vertical') {
        var pos = function (v) { return Math.max(0, v); };
        var tall = function (x) { return split ? x[2].reduce(function (a, s) { return a + pos(s[1]); }, 0) : pos(x[1]); };
        var most = Math.max.apply(null, g.map(tall)) || 1;
        return panel(b, legend + '<div class="dcols">' + g.map(function (x, i) {
          var t = tall(x), segs = split ? x[2].map(function (s) {
            return '<span style="height:' + (t ? pos(s[1]) / t * 100 : 0).toFixed(1) + '%;background:' + colour(s[0]) + '" title="' + esc(s[0]) + ': ' + esc(fmt(s[1], m)) + '"></span>';
          }).join('') : '<span style="height:100%;background:' + (i === 0 && g.length > 1 ? theme.top : theme.bar) + '"></span>';
          return '<div class="dcol"><span class="dcol-a"><span class="dcol-v">' + short(x[1], m) + '</span><span class="dcol-t" style="height:' + (t / most * 100).toFixed(1) + '%">' +
            segs + '</span></span><span class="dcol-k" title="' + esc(x[0]) + '">' + esc(x[0]) + '</span></div>';
        }).join('') + '</div>', finding);
      }
      return panel(b, legend + '<ul class="dbars">' + g.map(function (x, i) {
        return '<li><span class="dbar-k" title="' + esc(x[0]) + '">' + esc(x[0]) + '</span>' + track(x, i) + '<span class="dbar-v">' + short(x[1], m) + '</span></li>';
      }).join('') + '</ul>', finding);
    }

    // heatmap shades each cell from the Theme's first stop at 0 to its second at the largest cell; an empty one is left blank.
    function heatmap(b, rows) {
      var h = heat(b, rows, cols), m = money(b.value), top = null;
      if (!h.rows.length) return empty(b);
      h.cells.forEach(function (r, i) { r.forEach(function (v, j) { if (v != null && (!top || v > top[2])) top = [h.rows[i], h.cols[j], v]; }); });
      var n = [].concat.apply([], h.cells).filter(function (v) { return v != null; }).length, max = Math.max(0, top[2]) || 1;
      var th = function (k) { return '<th title="' + esc(k) + '">' + esc(k) + '</th>'; };
      return panel(b, '<div class="dheat"><table><thead><tr><th></th>' + h.cols.map(th).join('') + '</tr></thead><tbody>' + h.cells.map(function (r, i) {
        return '<tr>' + th(h.rows[i]) + r.map(function (v) {
          if (v == null) return '<td></td>';
          var c = mix(theme.heat[0], theme.heat[1], Math.max(0, v) / max);
          return '<td style="background:' + c + ';color:' + inkOn(c) + '">' + short(v, m) + '</td>';
        }).join('') + '</tr>';
      }).join('') + '</tbody></table></div>', n > 1 && top[2] > 0 ? 'Highest: ' + top[0] + ', ' + top[1] + ', ' + short(top[2], m) : '');
    }

    function donut(b, rows) {
      var g = groups(b.value, scope(b, rows, cols), b.group), m = money(b.value), tot = g.reduce(function (a, x) { return a + x[1]; }, 0);
      if (!tot) return empty(b);
      // Named before the tail folds into Other, which can outweigh the largest group.
      var finding = g.length > 1 ? 'Largest: ' + g[0][0] + ', ' + Math.round(g[0][1] / tot * 100) + '%' : '';
      var all = g.length;
      g = slices(b, rows, cols);
      var hue = function (i) { return donutColour(theme.donut, i, g.length, g.length < all); };
      var acc = 0, r = 60, C = 2 * Math.PI * r, segs = g.map(function (x, i) {
        var len = x[1] / tot * C, s = '<circle r="' + r + '" cx="80" cy="80" fill="none" stroke="' + hue(i) + '" stroke-width="28" stroke-dasharray="' + len + ' ' + (C - len) + '" stroke-dashoffset="' + (-acc) + '" transform="rotate(-90 80 80)"><title>' + esc(x[0]) + ': ' + fmt(x[1], m) + '</title></circle>';
        acc += len; return s;
      }).join('');
      return panel(b, '<div class="ddonut"><svg viewBox="0 0 160 160" role="img" aria-label="' + esc(b.label) + '">' + segs + '<text x="80" y="86" text-anchor="middle" class="dtot">' + short(tot, m) + '</text></svg><ul>' +
        g.map(function (x, i) { return '<li><i style="background:' + hue(i) + '"></i>' + esc(x[0]) + '<span>' + Math.round(x[1] / tot * 100) + '%</span></li>'; }).join('') + '</ul></div>',
        finding);
    }

    function table(b, rows) {
      var keys = (b.cols || []).filter(function (k) { return cols[k]; }), rs = tableRows(b, rows, cols);
      var head = keys.map(function (k) { return '<th' + (cols[k].type === 'number' ? ' class="num"' : '') + '>' + esc(cols[k].name) + '</th>'; }).join('');
      var body = rs.map(function (r) {
        return '<tr>' + keys.map(function (k) {
          var v = r[k], t = cols[k].type;
          if (v == null) return '<td></td>';
          return t === 'number' ? '<td class="num">' + fmt(+v, cols[k].money) + '</td>' : '<td>' + esc(t === 'date' ? dmy(v) : v) + '</td>';
        }).join('') + '</tr>';
      }).join('') || '<tr><td colspan="' + keys.length + '" class="dnone">No rows match the filters</td></tr>';
      return panel(b, '<button type="button" class="dcsv" data-csv="' + blocks.indexOf(b) + '">Download CSV</button><div class="dtable"><table><thead><tr>' + head + '</tr></thead><tbody>' + body + '</tbody></table></div>');
    }

    var DRAW = { line: line, bar: bar, heatmap: heatmap, donut: donut, table: table };
    function draw() {
      var rows = rowsNow();
      cardsEl.innerHTML = blocks.filter(function (b) { return b.kind === 'card'; }).map(function (b) { return card(b, rows); }).join('');
      chartsEl.innerHTML = blocks.filter(function (b) { return DRAW[b.kind]; }).map(function (b) {
        return noMatch(b, all, cols) ? panel(b, '<p class="dnone">No rows match</p>') : DRAW[b.kind](b, rows);
      }).join('');
    }
    draw();
    // Download CSV saves the table's rows under the filters now set, named after its label.
    chartsEl.addEventListener('click', function (e) {
      var btn = e.target.closest('[data-csv]'), b = btn && blocks[btn.getAttribute('data-csv')];
      if (!b) return;
      var a = document.createElement('a');
      a.href = URL.createObjectURL(new Blob([csv(b, rowsNow(), cols)], { type: 'text/csv;charset=utf-8' }));
      a.download = (b.label || 'table').replace(/[\\/:*?"<>|]/g, '-') + '.csv';
      a.click();
      setTimeout(function () { URL.revokeObjectURL(a.href); });
    });
    var width = innerWidth;
    addEventListener('resize', function () { if (innerWidth !== width) { width = innerWidth; draw(); } });
  }

  drawDashboard.compute = { cardValue: cardValue, noMatch: noMatch, timeline: timeline, bars: bars,
    heat: heat, slices: slices, donutColour: donutColour, tableRows: tableRows, csv: csv, paused: paused, iconOf: iconOf };
  drawDashboard.themes = Object.keys(THEMES);
  drawDashboard.icons = Object.keys(ICONS);
  window.drawDashboard = drawDashboard;
})();
