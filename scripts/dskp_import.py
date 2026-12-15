#!/usr/bin/env python3
"""Import KPM DSKP PDFs into CAVELMS through the Admin's normal single-upload form.

  dskp_import.py plan <dir> <manifest.csv>
  dskp_import.py upload <manifest.csv> --base URL [--state state.json] [--parallel 3] [--dry-run]
  dskp_import.py publish --base URL [--state state.json]
  dskp_import.py selftest

Python 3 stdlib plus the `pdftotext` binary. See README-dskp-import.md.
"""
import argparse
import base64
import csv
import getpass
import html
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
import uuid
from collections import Counter, OrderedDict
from http.cookies import SimpleCookie

MAX_BYTES = 30 << 20  # maxDSKPBytes in internal/app/dskps.go
MAX_SUBJECT = 100  # maxDSKPSubject
YEARS = ["Y1", "Y2", "Y3", "Y4", "Y5", "Y6", "F1", "F2", "F3", "F4", "F5"]  # teacherYears
POLL_SECONDS = 10
COLUMNS = ["path", "subject", "year", "language", "include", "reason"]

# ---------------------------------------------------------------- pure parsing (selftest covers this)


def years_from_folder(parts):
    """App year codes for the nearest 'Tahun n' / 'Tingkatan n [dan m]' folder, [] if none (or Tingkatan 6)."""
    for part in reversed(parts):
        m = re.match(r"Tahun (\d)\b", part)
        if m:
            codes = ["Y" + m.group(1)]
        else:
            m = re.match(r"Tingkatan (\d)(?: dan (\d))?", part)
            if not m:
                continue
            codes = ["F" + n for n in m.groups() if n]
        return [c for c in codes if c in YEARS]
    return []


NONDSKP = re.compile(r"sertai telegram|seikhlas|modul|spi kpm|panduan", re.I)
DSKP_MARK = re.compile(r"dskp|\bdk\b|kp2027|kssr|kssm|\bdlp\b", re.I)
SPECIAL = re.compile(
    r"pkhas|p khas|pend(?:idikan)?\.? khas|masalah pembelajaran|ketidakup|tu ?pendengaran|tu ?penglihatan"
    r"|pendengaran|penglihatan|suaian|pj\(s\)pk|\bmp\b|\bbl\b|english for communication|melayu komunikasi",
    re.I,
)
EN_NAME = re.compile(r"\b(mathematics|science|english|biology|physics|chemistry|additional|year|form|versi english)\b", re.I)
MONTH = r"(?:jan(?:uari)?|feb(?:ruari)?|mac|mar(?:ch)?|apr(?:il)?|mei|june?|jul(?:ai)?|ogos|aug(?:ust)?|sept?|okt|oct|nov|dis|dec)"
YEAR_TOKENS = [  # each captures up to two digits of the year(s) a filename names
    r"\b(?:tahun|thn|year)\s*(\d)(?!\d)(?:\s*(?:dan|and|-)?\s*(\d)(?!\d))?",
    r"\b(?:tingkatan|ting|form)\s*(\d)(?!\d)(?:\s*(?:dan|and|-)?\s*(\d)(?!\d))?",
    r"\bt(\d)(?!\d)(?:\s*(?:dan|and)?\s*t?(\d)(?!\d))?v?\b",
    r"\bf(\d)(?:\s*(?:dan|and)?\s*f?(\d))?(?!\d)",
    r"\by(\d)(?!\d)()",
]
NOISE = re.compile(
    r"\bversi english\b|\bkp2027\b|\bdk2027\b|\bdk\b|\bdskps?\b|\bdlp\b|\bkssr\b|\bkssm\b|\bsemakan\b|\brevised\b"
    r"|\bisbn\b|\bprint\b|\bcetak\b|\bcantik\b|\bterkini\b|\blatest\b|\bnew\b|\bfinal\b|\bedit(?:ed)?(?:new)?\b"
    r"|\bcover\b|\bdated\b|\bcefr\b|\bssem\b|\bmpv\b|\bcombine\b|-min\b|\bv\d*\b"
    r"|\b\d*" + MONTH + r"\d*\b|\b\d+\b|\(\s*\d*\s*\)",
    re.I,
)
EXPAND = [
    (r"\badditional mathematics\b", "matematik tambahan"),
    (r"\badditional science\b", "sains tambahan"),
    (r"\bmathematics\b", "matematik"),
    (r"\bscience\b", "sains"),
    (r"\bbiology\b", "biologi"),
    (r"\bchemistry\b", "kimia"),
    (r"\bphysics\b", "fizik"),
    (r"\benglish\b", "bahasa inggeris"),
    (r"\bbcsk\b", "bahasa cina sk"),
    (r"\bbck\b", "bahasa cina komunikasi"),
    (r"\bbm\b", "bahasa melayu"),
    (r"\bbi\b", "bahasa inggeris"),
    (r"\bbhs\b", "bahasa"),
    (r"\bb(?=\s+[a-z])", "bahasa"),
    (r"\bp(?=\s+(?:islam|moral|seni|muzik|khas|sains))", "pendidikan"),
    (r"\b(?:pend|pen)\b", "pendidikan"),
    (r"\bpjpk\b", "pendidikan jasmani dan pendidikan kesihatan"),
    (r"\bkom\b", "komunikasi"),
]
UPPER = {"sjk", "sjkc", "sjkt", "sk", "tmk"}
SMALL = {"dan", "atau", "di", "ke", "untuk", "dari", "bagi", "yang", "serta", "dengan"}


def title_malay(s):
    out = []
    for i, w in enumerate(s.split()):
        if w in UPPER:
            out.append(w.upper())
        elif i and w in SMALL:
            out.append(w)
        else:
            out.append("-".join(p.capitalize() for p in w.split("-")))
    return " ".join(out)


def clean_subject(stem):
    """(subject, year numbers the filename names, whether the name says it is English)."""
    s = stem.replace("_", " ")
    en_hint = bool(EN_NAME.search(s))
    s = re.sub(r"^\s*(?:\d+\s*[.\s]\s*)+", "", s)  # leading index: "1. 11 ", "001 "
    s = re.sub(r"\d{1,4}\s*[.\-/]\s*\d{1,2}\s*[.\-/]\s*\d{1,4}", " ", s)  # 19.6.2020, 30 -12-2020
    s = re.sub(r"\b\d{1,2}\.\d{1,2}\b", " ", s).lower()  # 17.9
    nums = set()
    for pat in YEAR_TOKENS:
        for m in re.finditer(pat, s):
            nums.update(int(g) for g in m.groups() if g)
        s = re.sub(pat, " ", s)
    s = s.replace(".", " ").replace("&", " dan ")
    s = re.sub(r"(?<=\s)-+(?=\s)", " ", s)
    s = NOISE.sub(" ", s)
    s = re.sub(r"[()]", " ", s)
    for pat, rep in EXPAND:
        s = re.sub(pat, rep, s)
    s = re.sub(r"[\s,:;]+", " ", s).strip(" -")  # a hyphen inside a word stays: al-quran
    s = re.sub(r"^(?:dan|atau)\s+|\s+(?:dan|atau)$", "", s)
    if s.startswith(("bahasa melayu", "bahasa inggeris")):  # SK is the default edition of these two
        s = re.sub(r"\bsk\b", "", s)
        s = " ".join(s.split())
    # An SJK edition of a Chinese or Tamil subject is named for its school type, as the other files name it.
    s = re.sub(r"\b(bahasa cina|kesusasteraan cina)\s+sjk\b(?!c)", r"\1 sjkc", s)
    s = re.sub(r"\b(bahasa tamil|kesusasteraan tamil)\s+sjk\b(?!t)", r"\1 sjkt", s)
    return title_malay(s), nums, en_hint


def foreign_script(text):
    """True when most letters are Chinese or Tamil (the app only has ms and en)."""
    letters = [c for c in text if c.isalpha()]
    odd = [c for c in letters if "一" <= c <= "鿿" or "஀" <= c <= "௿"]
    return len(letters) >= 50 and len(odd) / len(letters) > 0.3


def not_latin(text):
    """True when a DSKP's body is mostly letters outside A-Z: Tamil in an old font comes out as such, not as Tamil."""
    latin = sum(c.isascii() and c.isalpha() for c in text)
    other = sum(not c.isascii() and not c.isspace() for c in text)
    return other >= 500 and other > latin


EN_WORDS = {"the", "and", "of", "to", "is", "in", "for", "learning", "content", "students", "pupils", "that", "with", "are", "be", "by"}
MS_WORDS = {"dan", "yang", "untuk", "dengan", "murid", "kandungan", "pembelajaran", "di", "ini", "dalam", "atau", "pada", "kepada", "adalah", "oleh"}


def detect_language(text, subject, en_name):
    """'en' or 'ms' from the subject, the filename's English words and the first pages' text; ms by default."""
    if subject.lower().startswith("bahasa inggeris") or en_name:
        return "en"
    words = re.findall(r"[a-z]+", text.lower())
    score = sum(w in EN_WORDS for w in words) - sum(w in MS_WORDS for w in words)
    if re.search(r"english version|edisi bahasa inggeris|versi english", text, re.I):
        score += 50
    return "en" if score > 0 else "ms"


# ---------------------------------------------------------------- plan


CHINESE_TAMIL = re.compile(r"(Bahasa|Kesusasteraan) (Cina|Tamil)\b")


def first_pages_text(path, first=1, last=3):
    try:
        out = subprocess.run(["pdftotext", "-f", str(first), "-l", str(last), "-q", path, "-"], capture_output=True, timeout=120).stdout
    except (subprocess.TimeoutExpired, OSError):
        return ""
    return out.decode("utf-8", "replace")


def walk_pdfs(root):
    """(abs path, folder parts relative to root) of PDFs under Sekolah Rendah / Sekolah Menengah year folders."""
    found = []
    for dirpath, _, names in os.walk(root):
        parts = os.path.relpath(dirpath, root).split(os.sep)
        if re.match(r"(KAFA|Panduan|Prasekolah|Tingkatan 6)", parts[0]):
            continue
        if not years_from_folder(parts):
            continue
        found += [(os.path.join(dirpath, n), parts) for n in names if n.lower().endswith(".pdf")]
    # a "(1)" copy sorts after the original, so the original is the one kept on a duplicate
    found.sort(key=lambda f: (bool(re.search(r"\(\d\)\.pdf$", f[0], re.I)), f[0]))
    return found


def plan(root, out_csv):
    root = os.path.abspath(root)
    rows, seen = [], {}
    for path, parts in walk_pdfs(root):
        stem = os.path.splitext(os.path.basename(path))[0]
        norm = stem.replace("_", " ")
        subject, nums, en_name = clean_subject(stem)
        folder_years = years_from_folder(parts)
        reason, language = "", "ms"
        if NONDSKP.search(norm):
            reason = "filler file"
        elif not DSKP_MARK.search(norm):
            reason = "not a DSKP"
        elif os.path.getsize(path) > MAX_BYTES:
            reason = "over 30 MB"
        elif SPECIAL.search(norm):
            reason = "special education: later"
        elif not subject:
            reason = "subject not in filename"
        elif nums and not nums & {int(y[1:]) for y in folder_years}:
            reason = "filename says year %s, folder says %s" % ("/".join(map(str, sorted(nums))), "/".join(folder_years))
        elif len(subject) > MAX_SUBJECT:
            reason = "subject over 100 characters"
        else:
            text = first_pages_text(path)
            # A Chinese or Tamil DSKP often has a Malay cover: its body pages, or its subject, give it away. Some Tamil
            # ones use an old font whose text does not come out as Tamil letters at all, hence the subject rule.
            body = first_pages_text(path, 10, 25)
            if foreign_script(text) or foreign_script(body) or not_latin(body) or CHINESE_TAMIL.match(subject):
                reason = "not written in Malay or English: the app writes RPHs in those only"
            language = detect_language(text, subject, en_name)
        for year in folder_years:
            r = reason
            if not r:
                key = (subject.casefold(), year, language)
                if key in seen:
                    r = "duplicate of " + seen[key]
                else:
                    seen[key] = path
            rows.append(OrderedDict(path=path, subject=subject, year=year, language=language,
                                    include="no" if r else "yes", reason=r))
    rows.sort(key=lambda r: (YEARS.index(r["year"]), r["subject"].casefold(), r["path"]))
    with open(out_csv, "w", newline="", encoding="utf-8") as f:
        w = csv.DictWriter(f, COLUMNS)
        w.writeheader()
        w.writerows(rows)
    print_plan_summary(rows, out_csv)


def print_plan_summary(rows, out_csv):
    yes, no = Counter(), Counter()
    for r in rows:
        (yes if r["include"] == "yes" else no)[r["year"]] += 1
    print("wrote %d rows to %s\n" % (len(rows), out_csv))
    print("%-5s %8s %8s" % ("year", "included", "excluded"))
    for y in YEARS:
        if yes[y] or no[y]:
            print("%-5s %8d %8d" % (y, yes[y], no[y]))
    print("%-5s %8d %8d\n" % ("total", sum(yes.values()), sum(no.values())))
    reasons = Counter(re.sub(r"duplicate of .*", "duplicate", r["reason"]) for r in rows if r["include"] == "no")
    print("excluded by reason:")
    for k, n in reasons.most_common():
        print("  %4d  %s" % (n, k))
    subjects = Counter((r["subject"], r["language"]) for r in rows if r["include"] == "yes")
    print("\ndistinct subjects (included rows; n = rows, lang):")
    for (s, lang), n in sorted(subjects.items(), key=lambda kv: kv[0][0].casefold()):
        print("  %-60s %3d  %s" % (s, n, lang))


# ---------------------------------------------------------------- HTTP client for the Admin pages


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None  # surface 303s: the login cookie and the new DSKP's id are in them


class SessionLost(Exception):
    pass


YEAR_LABELS = {}
for _n in range(1, 7):
    YEAR_LABELS.update({"tahun %d" % _n: "Y%d" % _n, "year %d" % _n: "Y%d" % _n})
for _n in range(1, 6):
    YEAR_LABELS.update({"tingkatan %d" % _n: "F%d" % _n, "form %d" % _n: "F%d" % _n})
LANG_LABELS = {"malay": "ms", "bahasa melayu": "ms", "english": "en", "bahasa inggeris": "en"}
STATE_LABELS = {"reading": "reading", "sedang dibaca": "reading", "failed": "failed", "gagal": "failed",
                "draft": "draft", "draf": "draft", "published": "published", "diterbitkan": "published"}


def text_of(fragment):
    return " ".join(html.unescape(re.sub(r"<[^>]+>", " ", fragment)).split())


def parse_library(page):
    """Rows of the Admin's DSKP library table: dicts of id, subject, year, language, state (labels mapped to codes)."""
    rows = []
    for chunk in page.split("<tr")[1:]:
        m = re.search(r'href="?/admin/dskps/(\d+)"?', chunk)
        cells = re.findall(r"<td[^>]*>(.*?)</td>", chunk, re.S)
        if not m or len(cells) < 4:
            continue
        rows.append(dict(id=int(m.group(1)), subject=text_of(cells[0]),
                         year=YEAR_LABELS.get(text_of(cells[1]).lower(), "?"),
                         language=LANG_LABELS.get(text_of(cells[2]).lower(), "?"),
                         state=STATE_LABELS.get(text_of(cells[3]).lower(), "?")))
    return rows


def page_error(page):
    m = re.search(r'class="(?:up-err|field-err)"[^>]*>(.*?)</p>', page, re.S)
    return text_of(m.group(1)) if m else ""


class Client:
    def __init__(self, base, basic=None):
        self.base = base.rstrip("/")
        self.cookies = {}  # in memory only
        self.basic = "Basic " + base64.b64encode(("%s:%s" % basic).encode()).decode() if basic else None
        self.opener = urllib.request.build_opener(NoRedirect)

    def request(self, method, path, body=None, content_type=None):
        req = urllib.request.Request(self.base + path, data=body, method=method)
        if content_type:
            req.add_header("Content-Type", content_type)
        if self.basic:
            req.add_header("Authorization", self.basic)  # sent up front: Caddy would answer 401 otherwise
        if self.cookies:
            req.add_header("Cookie", "; ".join("%s=%s" % kv for kv in self.cookies.items()))
        try:
            resp = self.opener.open(req, timeout=300)
        except urllib.error.HTTPError as e:
            resp = e
        for line in resp.headers.get_all("Set-Cookie") or []:
            for name, morsel in SimpleCookie(line).items():
                if morsel.value:
                    self.cookies[name] = morsel.value
                else:
                    self.cookies.pop(name, None)
        status = getattr(resp, "status", None) or resp.code
        return status, resp.headers, resp.read().decode("utf-8", "replace")

    def admin_get(self, path):
        for attempt in range(5):  # a GET can be tried again: a long run outlives the odd network blip
            try:
                status, headers, page = self.request("GET", path)
                break
            except (urllib.error.URLError, OSError) as e:
                if attempt == 4:
                    raise
                print("  %s: %s, trying again in %d s" % (path, getattr(e, "reason", e), 15 * (attempt + 1)))
                time.sleep(15 * (attempt + 1))
        if status in (301, 302, 303) or status == 403:
            raise SessionLost("%s answered %d (%s): not logged in as the Admin" % (path, status, headers.get("Location", "")))
        return status, page

    def login(self, email, password):
        status, headers, page = self.request("POST", "/login", urllib.parse.urlencode({"email": email, "password": password}).encode(),
                                             "application/x-www-form-urlencoded")
        if status != 303:
            sys.exit("login failed: HTTP %d %s" % (status, page_error(page)))
        status, page = self.admin_get("/admin/dskps")
        if status != 200:
            sys.exit("login worked but /admin/dskps answered HTTP %d" % status)
        if re.search(r"DSKP reading is off|Bacaan DSKP ditutup", page):
            sys.exit("DSKP reading is off on %s: set OPENROUTER_DSKP_MODEL in its environment first. Nothing was uploaded." % self.base)

    def library(self):
        status, page = self.admin_get("/admin/dskps")
        if status != 200:
            raise SessionLost("library answered HTTP %d" % status)
        return parse_library(page)

    def upload(self, subject, year, language, pdf):
        boundary = uuid.uuid4().hex
        parts = []
        for name, value in (("subject", subject), ("year", year), ("language", language)):
            parts.append(('--%s\r\nContent-Disposition: form-data; name="%s"\r\n\r\n%s\r\n' % (boundary, name, value)).encode())
        parts.append(('--%s\r\nContent-Disposition: form-data; name="file"; filename="dskp.pdf"\r\n'
                      "Content-Type: application/pdf\r\n\r\n" % boundary).encode() + pdf + b"\r\n")
        parts.append(("--%s--\r\n" % boundary).encode())
        status, headers, page = self.request("POST", "/admin/dskps", b"".join(parts), "multipart/form-data; boundary=" + boundary)
        loc = headers.get("Location", "")
        m = re.fullmatch(r"/admin/dskps/(\d+)", loc)
        if status == 303 and m:
            return int(m.group(1)), ""
        if status == 303 and loc.startswith("/login"):
            raise SessionLost("upload redirected to /login")
        return 0, "HTTP %d: %s" % (status, page_error(page) or page[:200].strip())

    def delete_failed(self, dskp_id):
        """'' once a failed DSKP is deleted, 'missing' if the server answers 404 (an older server has no such route), else why not."""
        status, headers, page = self.request("POST", "/admin/dskps/%d/delete" % dskp_id)
        if status == 303 and headers.get("Location", "") == "/admin/dskps":
            return ""
        if status == 303 and headers.get("Location", "").startswith("/login"):
            raise SessionLost("delete redirected to /login")
        if status == 404:
            return "missing"
        return "HTTP %d: %s" % (status, page_error(page) or page[:200].strip())

    def publish(self, dskp_id):
        status, headers, page = self.request("POST", "/admin/dskps/%d/publish" % dskp_id)
        if status == 303 and headers.get("Location", "") == "/admin/dskps/%d" % dskp_id:
            return ""
        if status == 303 and headers.get("Location", "").startswith("/login"):
            raise SessionLost("publish redirected to /login")
        return "HTTP %d: %s" % (status, page_error(page) or page[:200].strip())


def connect(args):
    host = urllib.parse.urlparse(args.base).hostname or ""
    if not args.base.startswith("https://") and host not in ("localhost", "127.0.0.1", "::1"):
        sys.exit("refusing to send a password over plain http to %s" % host)
    basic = None
    if args.basic_user:
        basic = (args.basic_user, getpass.getpass("Basic auth password for %s: " % args.basic_user))
    client = Client(args.base, basic)
    client.login(input("Admin email: ").strip(), getpass.getpass("Admin password: "))
    return client


# ---------------------------------------------------------------- state


def load_state(path, base):
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            st = json.load(f)
        if st.get("base") != base.rstrip("/"):
            sys.exit("%s belongs to %s, not %s: use another --state file" % (path, st.get("base"), base))
        return st
    return {"base": base.rstrip("/"), "rows": {}}


def save_state(path, st):
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(st, f, indent=1, ensure_ascii=False)
    os.replace(tmp, path)  # Ctrl-C cannot leave half a file


def row_key(r):
    return "%s|%s" % (r["path"], r["year"])


def read_manifest(path):
    with open(path, newline="", encoding="utf-8") as f:
        return [r for r in csv.DictReader(f) if r["include"].strip().lower() == "yes"]


def check_row(r):
    """Reason a manifest row cannot be uploaded, '' if it can."""
    subject = " ".join(r["subject"].split())
    if not subject or len(subject) > MAX_SUBJECT:
        return "subject must be 1 to 100 characters"
    if r["year"] not in YEARS:
        return "year %r is not one of %s" % (r["year"], ", ".join(YEARS))
    if r["language"] not in ("ms", "en"):
        return "language %r is not ms or en" % r["language"]
    if not os.path.isfile(r["path"]):
        return "file not found"
    if os.path.getsize(r["path"]) > MAX_BYTES:
        return "over 30 MB"
    return ""


# ---------------------------------------------------------------- upload / publish


def clear_failed(client, st, library, exists):
    """Deletes the DSKPs this script uploaded that failed reading (the app keeps no PDF, so they cannot be read again), drops
    their rows from the state so this run uploads them again, and returns how many it cleared."""
    failed = {d["id"] for d in library if d["state"] == "failed"}
    cleared = 0
    for k, v in list(st["rows"].items()):
        if v["result"] != "uploaded" or v["id"] not in failed:
            continue
        err = client.delete_failed(v["id"])
        if err == "missing":
            print("the server has no delete for failed DSKPs (answered 404): it is an older version. Failed reads are left as they are.")
            break
        if err:
            print("%s %s %s: not deleted, %s" % (v["subject"], v["year"], v["language"], err))
            continue
        del st["rows"][k]
        exists.discard((v["subject"].casefold(), v["year"], v["language"]))
        cleared += 1
    return cleared


def upload(args):
    rows, st = read_manifest(args.manifest), None
    st = load_state(args.state, args.base)
    todo = [r for r in rows if st["rows"].get(row_key(r), {}).get("result") != "uploaded"]
    if args.dry_run:
        n = 0
        for r in rows:
            bad = check_row(r)
            done = st["rows"].get(row_key(r), {}).get("result") == "uploaded"
            n += not bad and not done
            print("%-8s %-45s %s %s %s" % ("done" if done else "invalid" if bad else "upload", r["subject"], r["year"], r["language"], bad or os.path.basename(r["path"])))
        print("\ndry run: %d to upload, %d done in %s. The library check (skip what is already there) needs a login, so it is not part of a dry run." % (n, len(rows) - len(todo), args.state))
        return
    client = connect(args)
    library = client.library()
    exists = {(d["subject"].casefold(), d["year"], d["language"]) for d in library}
    try:
        cleared = clear_failed(client, st, library, exists)
    except SessionLost as e:
        sys.exit("session lost (%s). Run again to continue." % e)
    save_state(args.state, st)
    print("cleared %d failed reads to upload again" % cleared)
    todo = [r for r in rows if st["rows"].get(row_key(r), {}).get("result") != "uploaded"]
    counts = Counter()
    try:
        for i, r in enumerate(todo, 1):
            subject = " ".join(r["subject"].split())
            label = "[%d/%d] %s %s %s" % (i, len(todo), subject, r["year"], r["language"])
            bad = check_row(r)
            if bad:
                counts["failed"] += 1
                st["rows"][row_key(r)] = {"result": "failed", "error": bad, "subject": subject, "year": r["year"], "language": r["language"]}
                print("%s: FAILED %s" % (label, bad))
            elif (subject.casefold(), r["year"], r["language"]) in exists:
                counts["skipped"] += 1
                print("%s: already in the library" % label)
            else:
                # wait until fewer than --parallel DSKPs are being read (no limit in the app: it starts one goroutine per upload)
                t0 = time.time()
                while sum(d["state"] == "reading" for d in client.library()) >= args.parallel:
                    if time.time() - t0 > args.wait_timeout:
                        raise TimeoutError("reads did not finish within %d s" % args.wait_timeout)
                    time.sleep(POLL_SECONDS)
                with open(r["path"], "rb") as f:
                    pdf = f.read()
                try:
                    dskp_id, err = (0, "not a PDF") if not pdf.startswith(b"%PDF-") else client.upload(subject, r["year"], r["language"], pdf)
                except (urllib.error.URLError, OSError) as e:  # the server closed the connection: it refused the upload early
                    dskp_id, err = 0, "connection failed: %s" % getattr(e, "reason", e)
                if err:
                    counts["failed"] += 1
                    st["rows"][row_key(r)] = {"result": "failed", "error": err, "subject": subject, "year": r["year"], "language": r["language"]}
                    print("%s: FAILED %s" % (label, err))
                else:
                    counts["uploaded"] += 1
                    exists.add((subject.casefold(), r["year"], r["language"]))
                    st["rows"][row_key(r)] = {"result": "uploaded", "id": dskp_id, "url": "%s/admin/dskps/%d" % (st["base"], dskp_id),
                                              "subject": subject, "year": r["year"], "language": r["language"]}
                    print("%s: uploaded as %d" % (label, dskp_id))
            save_state(args.state, st)
    except SessionLost as e:
        print("\nstopped: session lost (%s). Run again to continue." % e)
    except TimeoutError as e:
        print("\nstopped: %s. Run again to continue." % e)
    except KeyboardInterrupt:
        print("\ninterrupted. Run again to continue.")
    save_state(args.state, st)
    print("\nthis run: uploaded %d, skipped (already there) %d, failed %d" % (counts["uploaded"], counts["skipped"], counts["failed"]))
    try:
        by_id = {d["id"]: d["state"] for d in client.library()}
    except SessionLost:
        return
    mine = Counter(by_id.get(v["id"], "missing") for v in st["rows"].values() if v["result"] == "uploaded")
    print("uploaded by this script, now: reading %d, draft %d, failed reading %d, published %d, gone %d" % (
        mine["reading"], mine["draft"], mine["failed"], mine["published"], mine["missing"]))
    print("rows failed on upload in %s: %d (they are retried on the next run)" % (args.state, sum(v["result"] == "failed" for v in st["rows"].values())))


def publish(args):
    st = load_state(args.state, args.base)
    client = connect(args)
    by_id = {d["id"]: d["state"] for d in client.library()}
    ready = [(k, v) for k, v in st["rows"].items() if v["result"] == "uploaded" and by_id.get(v["id"]) == "draft"]
    print("%d drafts uploaded by this script have finished reading." % len(ready))
    if not ready or input("Publish them to Teachers? Type yes: ").strip() != "yes":
        return
    done = 0
    try:
        for k, v in ready:
            err = client.publish(v["id"])
            print("%s %s %s: %s" % (v["subject"], v["year"], v["language"], err or "published"))
            if not err:
                done += 1
                v["result"] = "published"
                save_state(args.state, st)
    except SessionLost as e:
        print("stopped: session lost (%s)" % e)
    print("published %d of %d" % (done, len(ready)))


# ---------------------------------------------------------------- selftest


def selftest():
    # folder -> app year codes
    assert years_from_folder(["Sekolah Rendah-x", "Sekolah Rendah", "Tahun 1 (DK 2027)"]) == ["Y1"]
    assert years_from_folder(["a", "Tahun 6 (KSSR)"]) == ["Y6"]
    assert years_from_folder(["a", "Tingkatan 1 (DK 2027)"]) == ["F1"]
    assert years_from_folder(["a", "Tingkatan 4 dan 5 (KSSM)"]) == ["F4", "F5"]
    assert years_from_folder(["a", "Tingkatan 6 (STPM, MPM)"]) == []
    assert years_from_folder(["a", "Sekolah Menengah"]) == []

    # filename -> subject (and the years the name itself says)
    def subj(stem):
        return clean_subject(stem)[0]

    assert subj("1. DK BAHASA MELAYU SK TAHUN 1_ISBN") == "Bahasa Melayu"
    assert subj("2. DK BAHASA MELAYU SJK TAHUN 1_ISBN") == "Bahasa Melayu SJK"
    assert subj("4. DK ALAM DAN MANUSIA PEMBELAJARAN BERSEPADU TAHUN 1_ISBN") == "Alam dan Manusia Pembelajaran Bersepadu"
    assert subj("6. KP2027_DK SAINS TINGKATAN 1_ ISBN") == "Sains"
    assert subj("7. DK2027_DK SEJARAH TINGKATAN 1_ISBN") == "Sejarah"
    assert subj("14. KP2027_DK SENI VISUAL SSeM TINGKATAN 1_ISBN") == "Seni Visual"
    assert subj("01 DSKP KSSR SEMAKAN 2017 BAHASA MELAYU TAHUN 2 v2") == "Bahasa Melayu"
    assert subj("06 DSKP KSSR SEMAKAN 2017 PENDIDIKAN ISLAM TAHUN 2 v2 13 Mei") == "Pendidikan Islam"
    assert subj("14 DSKP KSSR SEMAKAN 2017 BAHASA IBAN TAHUN 2 20171114 v2") == "Bahasa Iban"
    assert subj("44 DSKP KSSR Semakan 2017 Matematik Tahun 2 SJKT (1)") == "Matematik SJKT"
    assert subj("49 DSKP KSSR Semakan Tahun 2 Bahasa Inggeris CEFR SJK v2") == "Bahasa Inggeris SJK"
    assert subj("50 DSKP KSSR Semakan Tahun 2 Bahasa Inggeris CEFR SK v2") == "Bahasa Inggeris"
    assert subj("6 DSKP KSSR Semakan 2017 Science Year 2") == "Sains"
    assert subj("DSKP KSSR (Semakan 2017) Pendidikan Jasmani dan Pendidikan Kesihatan Tahun 2") == "Pendidikan Jasmani dan Pendidikan Kesihatan"
    assert subj("001_DSKP_KSSR_Semakan_2017_BI_SK_Thn3 print") == "Bahasa Inggeris"
    assert subj("002_DSKP_KSSR_Semakan_2017_BI_SJK_Thn3 print") == "Bahasa Inggeris SJK"
    assert subj("012 DSKP KSSR SEMAKAN 2017 BAHASA CINA SK TAHUN 3") == "Bahasa Cina SK"
    assert subj("003 DSKP KSSR SEMAKAN 2017 BAHASA CINA TAHUN 3") == "Bahasa Cina"
    assert subj("007_DSKP_KSSR_SEMAKAN 2017_BHS CINA SK_TAHUN 5 PRINT") == "Bahasa Cina SK"
    assert subj("019_DSKP_KSSR_SEMAKAN 2017_BHS CINA SJKC TAHUN 5 PRINT") == "Bahasa Cina SJKC"
    assert subj("008_DSKP KSSR SEMAKAN 2017 Bhs Tamil SK TAHUN 5 19.6.2020 TERKINI print") == "Bahasa Tamil SK"
    assert subj("023_DSKP KSSR Semakan 2017_B.SEMAI TAHUN 5  22.6.2020 Print") == "Bahasa Semai"
    assert subj("016_DSKP KSSR Semakan 2017 SEjarah TAHUN 5_10 Sep 2019 Print") == "Sejarah"
    assert subj("DSKP BM TAHUN 4 SK_LATEST") == "Bahasa Melayu"
    assert subj("DSKPs_BCSK_Y4_Mac26") == "Bahasa Cina SK"
    assert subj("DSKP_BCK_F2_Sep18") == "Bahasa Cina Komunikasi"
    assert subj("DSKP KEMAHIRAN HIDUP ASAS TAHUN 4_6 DEC 2019") == "Kemahiran Hidup Asas"
    assert subj("DSKP KSSR SEMAKAN 2017 BAHASA TAMIL SK TAHUN 4v") == "Bahasa Tamil SK"
    assert subj("DSKP ENGLISH YEAR 5 SK 30 -12-2020 Latest") == "Bahasa Inggeris"
    assert subj("DSKP KSSR Revised 2017 Mathematics Year 5_Versi English") == "Matematik"
    assert subj("4. DLP_DSKP KSSR Revised 2017 Science Year 6_ISBN") == "Sains"
    assert subj("DSKP TAHUN 4 SEMAKAN 2017 (1)") == ""
    assert subj("057 DSKP KSSM Tingkatan 2 Bahasa Melayu v2 Edit 3 Nov 2017") == "Bahasa Melayu"
    assert subj("058 DSKP KSSM Tingkatan 2 Matematik v2 2_021117_Cover") == "Matematik"
    assert subj("060 DSKP KSSM Tingkatan 2 Sejarah v2 31okt 2017") == "Sejarah"
    assert subj("076 DSKP KSSM Tingkatan 2 Bahasa Jepun v2 Editednew") == "Bahasa Jepun"
    assert subj("079 DSKP KSSM SSeM Tingkatan 2 Seni Muzik v2 Cetak Cantik") == "Seni Muzik"
    assert subj("2. 078 DSKP KSSM SSeM Tingkatan 2 Seni Visual v2 01112017") == "Seni Visual"
    assert subj("10. KP2027_DK PEND SENI VISUAL TINGKATAN 1_ISBN") == "Pendidikan Seni Visual"
    assert subj("044_DSKP_KSSM_BHS CINA KOMUNIKASI_F3_2020.06.22 Cetak") == "Bahasa Cina Komunikasi"
    assert subj("045_DSKP_KSSM_BHS CINA KOM_F45_5-2020.06.18") == "Bahasa Cina Komunikasi"
    assert subj("053_DSKP_KSSM_BHS. CINA_F4F5_2020.06.22_Cetak") == "Bahasa Cina"
    assert subj("046_DSKP_KSSM_B_Melayu_Ting4_5") == "Bahasa Melayu"
    assert subj("049_DSKP_KSSM_Sejarah_Ting4_5 (1)") == "Sejarah"
    assert subj("102_DSKP KSSM PENDIDIKAN AL-QURAN DAN AL-SUNNAH T4 DAN T5v") == "Pendidikan Al-Quran dan Al-Sunnah"
    assert subj("003 DSKP KSSR SEMAKAN 2017 BAHASA CINA SJK TAHUN 3") == "Bahasa Cina SJKC"
    assert subj("DSKP KSSR SEMAKAN 2017 BAHASA TAMIL SJK TAHUN 5") == "Bahasa Tamil SJKT"
    assert subj("DSKP KSSR SEMAKAN 2017 MATEMATIK SJKC TAHUN 4") == "Matematik SJKC"
    assert subj("103_DSKP KSSM PENDIDIKAN SYARIAH ISLAMIAH T4 _5v") == "Pendidikan Syariah Islamiah"
    assert subj("109_DSKP KSSM PENGAJIAN KEUSAHAWANAN TING 4  5") == "Pengajian Keusahawanan"
    assert subj("122_DSKP KSSM MPV MENSERVIS MOTOSIKAL v2-min") == "Menservis Motosikal"
    assert subj("129_DSKP KSSM MPV PENJAGAAN MUKA DAN PENGGAYAAN RAMBUT T4 DAN T5 v2-min") == "Penjagaan Muka dan Penggayaan Rambut"
    assert subj("DSKP Additional Mathematics Form 4 and 5 DLP dated 29092020") == "Matematik Tambahan"
    assert subj("DSKP KSSM Additional Science Form 4 and 5_Versi English") == "Sains Tambahan"
    assert subj("DSKP KSSM Biology Form 4 and 5_Versi English") == "Biologi"
    assert subj("DSKP KSSM Reka Bentuk dan Teknologi Tingkatan 2") == "Reka Bentuk dan Teknologi"
    assert subj("065_DSKP_KSSM_Kesusasteraan_Inggeris_Ting4_5") == "Kesusasteraan Inggeris"
    assert subj("042_DSKP_KSSM_B_Inggeris_Ting3") == "Bahasa Inggeris"
    # the years a filename names, for the folder check
    assert clean_subject("1. 11 DSKP KSSM Tingkatan 1 Pendidikan Seni Visual")[1] == {1}
    assert clean_subject("DSKP KEMAHIRAN HIDUP ASAS TAHUN 4_6 DEC 2019")[1] == {4, 6}
    assert clean_subject("109_DSKP KSSM PENGAJIAN KEUSAHAWANAN TING 4  5")[1] == {4, 5}
    assert clean_subject("DSKP KSSM Mathematics Form 4 and 5_Versi English")[1] == {4, 5}
    assert clean_subject("01 DSKP KSSR SEMAKAN 2017 BAHASA MELAYU")[1] == set()

    # special education and non-DSKP files
    for s in ["017 DSKP KSSR PENDIDIKAN KHAS SEMAKAN 2017 KETIDAKUPAYAAN PENDENGARAN BAHASA MELAYU SUAIAN TAHUN 2",
              "023 DSKP KSSR PENDIDIKAN KHAS SEMAKAN 2017 MASALAH PEMBELAJARAN ASAS 3M 19 5 2016",
              "KSSR PKhas Ketidakupyaan Penglihatan T3 - PSV Suaian", "KSSR Semakan BL T3 - PJ(S)PK",
              "25_DSKP KSSR SEMAKAN 2017 MP PENDIDIKAN ISLAM TAHUN 6_ISBN", "DSKP BM SUAIAN TAHUN 4  17.9",
              "074_DSKP_KSSM_PKhas_B_Melayu_Komunikasi_Ting4_5 new print"]:
        assert SPECIAL.search(s.replace("_", " ")), s
    for s in ["122_DSKP KSSM MPV MENSERVIS MOTOSIKAL", "057 DSKP KSSM Tingkatan 2 Bahasa Melayu v2",
              "064_DSKP_KSSM_Kesusasteraan_Melayu_Komunikatif_Ting4_5", "24. KP2027_DK BAHASA CINA KOMUNIKASI TINGKATAN 1_ISBN"]:
        assert not SPECIAL.search(s.replace("_", " ")), s
    assert NONDSKP.search("Sertai Telegram Cikgu2Cikgu") and NONDSKP.search("Modul Program Transisi Tahun Satu ISBN")
    assert not DSKP_MARK.search("SPI KPM Bil. 7 Tahun 2026") and DSKP_MARK.search("1. DK BAHASA MELAYU SK TAHUN 1 ISBN")

    # language
    assert detect_language("", "Bahasa Inggeris", False) == "en"  # BI DSKPs are in English
    assert detect_language("", "Matematik", True) == "en"  # "Mathematics Year 5" in the name, scanned cover
    assert detect_language("", "Matematik", False) == "ms"  # nothing to go on: ms
    assert detect_language("Dokumen Standard Kurikulum dan Pentaksiran untuk murid yang belajar di sekolah", "Sains", False) == "ms"
    assert detect_language("Curriculum and Assessment Standard Document. The content and learning standard of the subject", "Kesusasteraan Inggeris", False) == "en"
    assert detect_language("Edisi Bahasa Inggeris", "Sejarah", False) == "en"
    assert foreign_script("数学课程标准文件 " * 20) and not foreign_script("Bahasa Cina dan 数学 " + "murid yang belajar " * 20)
    assert foreign_script("கணித பாடத்திட்டம் " * 20)
    assert not_latin("\u00ae\u00b5\u00a6" * 400) and not not_latin("Standard Pembelajaran murid " * 200)

    # the library table, as rendered in either language
    page = ('<tr><th>Subjek</th></tr><tr>\n<td><a class="cell-course" href="/admin/dskps/12">Pendidikan Seni &amp; Reka</a></td>'
            "<td>Tahun 4</td><td>Bahasa Inggeris</td><td>Sedang dibaca</td><td></td><td></td></tr>"
            '<tr><td><a class="cell-course" href="/admin/dskps/3">Sains</a></td><td>Form 2</td><td>Malay</td><td>Draft</td><td>5</td></tr>')
    assert parse_library(page) == [dict(id=12, subject="Pendidikan Seni & Reka", year="Y4", language="en", state="reading"),
                                   dict(id=3, subject="Sains", year="F2", language="ms", state="draft")]
    assert page_error('<p class="up-err" role="alert"><svg class="i"><use href="x"/></svg>Pick the year.</p>') == "Pick the year."

    # failed reads are deleted and their rows dropped, so the run uploads them again
    class Fake:
        def __init__(self, answer):
            self.answer, self.deleted = answer, []

        def delete_failed(self, dskp_id):
            self.deleted.append(dskp_id)
            return self.answer

    def state():
        row = lambda i, subject: {"result": "uploaded", "id": i, "subject": subject, "year": "Y4", "language": "ms"}
        return {"rows": {"a": row(1, "Sains"), "b": row(2, "Sejarah"), "c": row(3, "Geografi"), "d": {"result": "failed", "error": "x"}}}

    lib = [dict(id=1, state="failed"), dict(id=2, state="draft"), dict(id=9, state="failed")]  # 9 is not this script's
    st, exists, fake = state(), {("sains", "Y4", "ms"), ("sejarah", "Y4", "ms")}, Fake("")
    assert clear_failed(fake, st, lib, exists) == 1 and fake.deleted == [1]
    assert sorted(st["rows"]) == ["b", "c", "d"] and exists == {("sejarah", "Y4", "ms")}
    st, fake = state(), Fake("missing")  # an older server: nothing changes
    assert clear_failed(fake, st, lib, set()) == 0 and fake.deleted == [1] and len(st["rows"]) == 4
    print("selftest ok")


# ---------------------------------------------------------------- main


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("plan")
    p.add_argument("dir")
    p.add_argument("manifest")
    for name in ("upload", "publish"):
        p = sub.add_parser(name)
        if name == "upload":
            p.add_argument("manifest")
            p.add_argument("--parallel", type=int, default=3, help="most DSKPs in the Reading state at once")
            p.add_argument("--wait-timeout", type=int, default=3600, help="seconds to wait for a free reading slot before stopping")
            p.add_argument("--dry-run", action="store_true")
        p.add_argument("--base", required=True, help="e.g. https://cavelms.com")
        p.add_argument("--state", default="dskp-state.json")
        p.add_argument("--basic-user", help="HTTP basic auth user (staging); the password is prompted for")
    sub.add_parser("selftest")
    args = ap.parse_args()
    if args.cmd == "plan":
        plan(args.dir, args.manifest)
    elif args.cmd == "upload":
        upload(args)
    elif args.cmd == "publish":
        publish(args)
    else:
        selftest()


if __name__ == "__main__":
    main()
