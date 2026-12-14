# PROTOTYPE (#664): writes the mock's pages. Run: python3 build.py, then serve this folder (see README.md).
NAV = [("index", "RPH", "i-calendar-dots"), ("schedule", "Jadual saya", "i-clock"), ("opr", "OPR", "i-file-pdf"),
       ("dskps", "DSKP anda", "i-book-open"), ("profile", "Profil guru", "i-user-circle"), ("membership", "Keahlian saya", "i-seal-percent")]
ICON = '<svg class="i" aria-hidden="true"><use href="/static/icons.svg#{}"/></svg>'


def page(name, title, current, body):
    side = "".join(f'<a href="{k}.html"{" aria-current=\"page\"" if k == current else ""}>{ICON.format(ic)}{label}</a>' for k, label, ic in NAV)
    menu = "".join(f'<a href="{k}.html"{" aria-current=\"page\"" if k == current else ""}>{label}</a>' for k, label, _ in NAV)
    html = f'''<!doctype html>
<html lang="ms"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/static/cavelms.css"><link rel="stylesheet" href="/mock.css"><title>{title} · Teachers Portal (mock)</title></head>
<body>
<header class="site-header"><div class="wrap site-header-in">
 <a class="brand" href="index.html"><img src="/static/cavelms-logo.webp" alt="CAVELMS Teachers Portal" class="brand-logo" width="922" height="160"></a>
 <div class="site-header-right" style="margin-left:auto"><span class="lang-switch"><b>BM</b> <span aria-hidden="true">|</span> EN</span><span class="hdr-who">Cikgu Nurul</span></div>
</div></header>
<details class="tp-menu"><summary>{ICON.format("i-list")}Menu</summary><nav aria-label="Teachers Portal">{menu}<a href="#">CAVELMS</a></nav></details>
<div class="tp">
 <aside class="tp-side"><nav aria-label="Teachers Portal">{side}<hr><a class="tp-to" href="#">{ICON.format("i-arrow-square-out")}Ke CAVELMS</a></nav></aside>
 <main class="tp-main" id="main">
{body}
 <p class="tp-sample">Mock dengan data contoh (#664). Tiada yang disimpan.</p>
 </main>
</div>
</body></html>
'''
    open(f"{name}.html", "w").write(html)


def slot(cls, s, t, subj, klass, line, href="rph.html"):
    if cls == "done":
        return f'<a class="slot done {s}" href="{href}"><span class="t">{t}</span><h3>{subj}</h3><p class="k">{klass}</p><p class="tick">{ICON.format("i-check")}{line}</p></a>'
    if cls == "nodskp":
        return f'<div class="slot nodskp"><span class="t">{t}</span><h3>{subj}</h3><p class="k">{klass}</p><p>Tiada DSKP lagi</p><a class="btn btn-ghost btn-sm" href="dskps.html">{ICON.format("i-upload-simple")}Muat naik DSKP</a></div>'
    return f'<div class="slot empty {s}"><span class="t">{t}</span><h3>{subj}</h3><p class="k">{klass}</p><p>{line}</p><a class="btn btn-solid btn-sm" href="rph.html">{ICON.format("i-pencil-simple")}Tulis</a></div>'


DAYS = [
    ("isn", "Isnin", "1 Feb", [("done", "s1", "8:30 – 9:30", "Sains", "5 Bestari", "SP 2.1.2"),
                                ("done", "s2", "10:30 – 11:30", "Matematik", "4 Cemerlang", "SP 1.3.2"),
                                ("rest",), ("done", "s3", "11:30 – 12:30", "B. Inggeris", "4 Amanah", "SP 1.1.1")]),
    ("sel", "Selasa", "2 Feb", [("done", "s2", "7:30 – 8:30", "Matematik", "5 Dinamik", "SP 3.1.4"),
                                 ("done", "s1", "8:30 – 9:30", "Sains", "4 Amanah", "SP 1.1.1"),
                                 ("rest",), ("done", "s2", "12:30 – 13:30", "Matematik", "4 Cemerlang", "SP 1.3.3")]),
    ("rab", "Rabu", "3 Feb", [("done", "s1", "7:30 – 8:30", "Sains", "4 Amanah", "SP 1.1.2"),
                               ("rest",), ("empty", "s2", "11:30 – 12:30", "Matematik", "5 Dinamik", "SP 3.2.1 seterusnya"),
                               ("empty", "s1", "12:30 – 13:30", "Sains", "5 Bestari", "SP 2.1.3 seterusnya")]),
    ("kha", "Khamis", "4 Feb", [("done", "s3", "8:30 – 9:30", "B. Inggeris", "5 Bestari, 5 Cemerlang", "SP 2.1.1"),
                                 ("rest",), ("empty", "s1", "11:00 – 12:00", "Sains", "4 Amanah", "SP 1.1.3 seterusnya"),
                                 ("nodskp", "", "12:30 – 13:30", "Pendidikan Moral", "4 Amanah", "")]),
    ("jum", "Jumaat", "5 Feb", [("done", "s2", "7:30 – 8:30", "Matematik", "4 Cemerlang", "SP 1.4.1"),
                                 ("empty", "s1", "8:30 – 9:30", "Sains", "5 Bestari", "SP 2.1.4 seterusnya")]),
]


def week():
    tabs, cols = [], []
    for key, name, date, slots in DAYS:
        real = [x for x in slots if x[0] != "rest"]
        done = sum(1 for x in real if x[0] == "done")
        pips = "".join('<i></i>' if x[0] == "done" else '<i class="o"></i>' for x in real)
        on = key == "rab"
        tabs.append(f'<a href="#{key}"{" class=\"on\"" if on else ""}><b>{name[:3]}</b>{date.split()[0]}<span class="pips">{pips}</span></a>')
        inner = "".join('<p class="rest">Rehat 10:00 – 10:30</p>' if x[0] == "rest" else slot(*x) for x in slots)
        cols.append(f'<section class="day{" shown" if on else ""}" id="{key}"><h2>{name} <span>{done}/{len(real)}</span></h2>{inner}</section>')
    return f'''
 <div class="wk-head"><div><h1>Minggu 5</h1><p>1 – 5 Februari 2027 · Penggal 1 · Kumpulan B</p></div>
  <div class="wk-nav"><a class="wk-step" href="#" aria-label="Minggu sebelum">{ICON.format("i-caret-left")}</a><a class="wk-step" href="#" aria-label="Minggu seterusnya">{ICON.format("i-caret-right")}</a><a class="btn btn-quiet" href="year.html">{ICON.format("i-calendar-dots")}Setahun</a></div></div>
 <div class="wk-bar"><p class="wk-count"><strong>9 / 14</strong>RPH ditulis<span class="wk-left">40 RPH lagi boleh ditulis minggu ini</span></p>
  <a class="btn btn-solid btn-lg" href="#">{ICON.format("i-pencil-simple")}Tulis minggu saya · 4 Slot</a></div>
 <nav class="day-tabs" aria-label="Hari">{"".join(tabs)}</nav>
 <div class="days">{"".join(cols)}</div>'''


def year():
    def wk(n, dates, done, total, state=""):
        pct = int(100 * done / total) if total else 0
        lbl = "Minggu ini" if state == "now" else (f"{done}/{total} RPH" if state != "later" else f"{total} Slot")
        return f'<a class="week {state}" href="index.html"><b>M{n}</b><small>{dates}</small><small>{lbl}</small><span class="meter"><i style="width:{pct}%"></i></span></a>'
    t1 = [wk(1, "4 – 8 Jan", 17, 17), wk(2, "11 – 15 Jan", 16, 16), wk(3, "18 – 22 Jan", 17, 17), wk(4, "25 – 29 Jan", 15, 17),
          wk(5, "1 – 5 Feb", 9, 14, "now"), wk(6, "8 – 12 Feb", 0, 15, "later"), wk(7, "15 – 19 Feb", 0, 17, "later"),
          wk(8, "22 – 26 Feb", 0, 17, "later"), wk(9, "1 – 5 Mac", 0, 17, "later"),
          '<p class="holiday"><b>Cuti Penggal 1</b><span>6 – 14 Mac · 9 hari</span></p>',
          wk(10, "15 – 19 Mac", 0, 17, "later"), wk(11, "22 – 26 Mac", 0, 17, "later"), wk(12, "29 Mac – 2 Apr", 0, 17, "later")]
    return f'''
 <div class="wk-head"><div><h1>Takwim 2027</h1><p>Kumpulan B · Selangor · 42 minggu persekolahan</p></div>
  <div class="wk-nav"><a class="btn btn-ghost" href="index.html">Minggu ini</a></div></div>
 <section class="term"><h2>Penggal 1</h2><div class="weeks">{"".join(t1)}</div></section>
 <section class="term"><h2>Penggal 2</h2><div class="weeks">{wk(20, "7 – 11 Jun", 0, 17, "later")}{wk(21, "14 – 18 Jun", 0, 17, "later")}{wk(22, "21 – 25 Jun", 0, 17, "later")}</div></section>'''


def klass():
    reached = 4
    dots = "".join(f'<i class="sp{" r" if i < reached else (" next" if i == reached else "")}" style="left:{i * 100 / 13:.1f}%"></i>' for i in range(14))
    rows = [("2.1.1", "Mengenal pasti keperluan asas haiwan", "r", "Isnin 25 Jan"), ("2.1.2", "Menerangkan cara haiwan bernafas", "r", "Isnin 1 Feb"),
            ("2.1.3", "Mengelaskan haiwan mengikut cara pembiakan", "next", "Rabu 3 Feb · belum ditulis"), ("2.1.4", "Menjelaskan kitar hidup haiwan", "", "Jumaat 5 Feb"),
            ("2.1.5", "Berkomunikasi tentang penjagaan haiwan", "", "")]
    lis = "".join(f'<li class="{c}"><code>{n}</code><span>{d}</span><span class="when">{w}</span></li>' for n, d, c, w in rows)
    return f'''
 <div class="wk-head"><div><h1>Sains · 5 Bestari</h1><p>DSKP Sains Tahun 5 (Bahasa Melayu) · 3 Slot seminggu</p></div>
  <div class="wk-nav"><a class="btn btn-quiet" href="index.html">{ICON.format("i-caret-left")}Minggu 5</a></div></div>
 <section class="route s1"><p class="wk-count"><strong>SP 2.1.2</strong>dicapai, 9 daripada 38 SP</p>
  <div class="route-line"><span class="reach" style="width:{(reached - 1) * 100 / 13:.1f}%"></span>{dots}</div>
  <p class="route-legend"><span>SK 1.1 Kemahiran saintifik</span><span>SK 6.2 Bumi dan sains angkasa</span></p>
  <div class="sk"><h3>SK 2.1 Haiwan</h3><ol>{lis}</ol></div></section>'''


def rph():
    phrases = ["___ daripada ___ murid mencapai objektif.", "Objektif tercapai. Murid dapat ...", "Objektif tercapai sebahagian; ulang kaji ...", "Murid aktif dan bekerjasama."]
    return f'''
 <div class="wk-head s1"><div><h1>Sains · 5 Bestari</h1><p>Isnin, 1 Februari 2027 · 8:30 – 9:30 · 32 murid</p></div>
  <div class="wk-nav"><a class="btn btn-quiet" href="index.html">{ICON.format("i-caret-left")}Minggu 5</a></div></div>
 <div class="rph-meta s1"><span class="chip">Sains</span><span><b>Tema</b> Sains hayat</span><span><b>Tajuk</b> Haiwan</span><a href="class.html">Laluan DSKP kelas ini</a></div>
 <div class="rph-actions"><a class="btn btn-ghost btn-sm" href="#">{ICON.format("i-printer")}Cetak</a><a class="btn btn-quiet btn-sm" href="#">{ICON.format("i-stack")}Salin ke Slot lain</a><a class="btn btn-quiet btn-sm" href="#">{ICON.format("i-pencil-simple")}Tulis semula</a><a class="btn btn-danger btn-sm" href="#">{ICON.format("i-trash")}Padam</a></div>
 <form class="rph-body">
  <div class="rph-std"><p><b>Standard Kandungan</b> 2.1 Haiwan</p><p><b>Standard Pembelajaran</b> 2.1.2 Menerangkan cara haiwan bernafas melalui paru-paru, insang, spirakel dan kulit lembap.</p></div>
  <div><label for="obj">Objektif pembelajaran</label><textarea id="obj">Pada akhir pembelajaran, murid dapat:
1. Menamakan empat organ pernafasan haiwan.
2. Memadankan sekurang-kurangnya enam haiwan dengan organ pernafasannya.</textarea></div>
  <div><label for="kk">Kriteria kejayaan</label><textarea id="kk">Murid berjaya jika dapat memadankan enam haiwan dengan betul dalam lembaran kerja.</textarea></div>
  <div><label for="akt">Aktiviti</label><textarea id="akt" style="min-height:9rem">Permulaan (5 minit): Guru menunjukkan video ikan dan katak bernafas; murid meneka perbezaannya.
Perkembangan (45 minit): Murid dalam kumpulan mengelaskan kad gambar 12 haiwan mengikut organ pernafasan, kemudian membentangkan satu kumpulan.
Penutup (10 minit): Kuiz lisan pantas dan rumusan bersama.</textarea></div>
  <div><label for="bbm">BBM</label><textarea id="bbm">Video pendek, kad gambar haiwan, lembaran kerja padanan.</textarea></div>
  <div><label for="emk">EMK</label><textarea id="emk">Kreativiti dan inovasi; nilai murni: menyayangi haiwan.</textarea></div>
  <div><label for="pen">Pentaksiran</label><textarea id="pen">Lembaran kerja padanan; pemerhatian semasa pembentangan kumpulan.</textarea></div>
  <div class="rph-refl"><label for="ref">Refleksi</label><textarea id="ref" placeholder="Isi selepas kelas."></textarea>
   <div class="phrases">{"".join(f'<button type="button">{p}</button>' for p in phrases)}</div></div>
  <div class="rph-save"><span>Ditulis Ahad 31 Jan, 21:14 · disunting 21:20</span><button class="btn btn-solid" type="button">Simpan</button></div>
 </form>'''


def schedule():
    days = [("Isnin", [("s1", "8:30 – 9:30", "Sains", "5 Bestari"), ("s2", "10:30 – 11:30", "Matematik", "4 Cemerlang"), ("s3", "11:30 – 12:30", "B. Inggeris", "4 Amanah")]),
            ("Selasa", [("s2", "7:30 – 8:30", "Matematik", "5 Dinamik"), ("s1", "8:30 – 9:30", "Sains", "4 Amanah"), ("s2", "12:30 – 13:30", "Matematik", "4 Cemerlang")]),
            ("Rabu", [("s1", "7:30 – 8:30", "Sains", "4 Amanah"), ("s2", "11:30 – 12:30", "Matematik", "5 Dinamik"), ("s1", "12:30 – 13:30", "Sains", "5 Bestari")]),
            ("Khamis", [("s3", "8:30 – 9:30", "B. Inggeris", "5 Bestari, 5 Cemerlang"), ("s1", "11:00 – 12:00", "Sains", "4 Amanah"), ("s6", "12:30 – 13:30", "Pendidikan Moral", "4 Amanah")]),
            ("Jumaat", [("s2", "7:30 – 8:30", "Matematik", "4 Cemerlang"), ("s1", "8:30 – 9:30", "Sains", "5 Bestari")])]
    cols = "".join(f'<section class="day"><h2>{d} <span>{len(ss)}</span></h2>' + "".join(f'<a class="slot {s}" href="#"><span class="t">{t}</span><h3>{su}</h3><p>{k}</p></a>' for s, t, su, k in ss) + '</section>' for d, ss in days)
    return f'''
 <div class="wk-head"><div><h1>Jadual saya</h1><p>Diisi sekali. Perubahan berkuat kuasa mulai Minggu 5.</p></div></div>
 <div class="sched">{cols}</div>
 <form class="sched-add"><h2>Tambah Slot</h2><div class="fields">
  <div><label for="d">Hari</label><select id="d"><option>Isnin</option></select></div>
  <div><label for="m">Mula</label><input id="m" type="time" value="07:30"></div>
  <div><label for="tm">Tamat</label><input id="tm" type="time" value="08:30"></div>
  <div><label for="su">Subjek</label><select id="su"><option>Sains</option><option>Matematik</option></select></div>
  <div><label for="ta">Tahun</label><select id="ta"><option>Tahun 5</option></select></div>
  <div><label for="mu">Bilangan murid</label><input id="mu" inputmode="numeric" placeholder="Pilihan"></div>
  <div class="wide"><label>Kelas</label><div class="classes"><label><input type="checkbox" checked> Bestari</label><label><input type="checkbox"> Cemerlang</label><label><input type="checkbox"> Dinamik</label></div></div>
 </div><p style="margin-top:var(--space-4)"><button class="btn btn-solid" type="button">{ICON.format("i-plus")}Tambah Slot</button></p></form>'''


page("index", "RPH · Minggu 5", "index", week())
page("year", "Takwim 2027", "index", year())
page("class", "Sains · 5 Bestari", "index", klass())
page("rph", "RPH Sains 5 Bestari", "index", rph())
page("schedule", "Jadual saya", "schedule", schedule())
for k, label, _ in NAV[2:]:
    page(k, label, k, f'<div class="wk-head"><div><h1>{label}</h1><p>Halaman sedia ada, dipindah ke bawah sidebar. Tidak dilakar dalam mock ini.</p></div></div>')
