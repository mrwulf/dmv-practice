"""Download the official Nevada sources and turn them into plain text for build.py.

Usage: uv run --no-project --with pypdf==5.9.0 python -I tools/nevada/fetch.py <scratch>
Writes <scratch>/raw (downloads, untrusted) and <scratch>/text (page and statute text).
"""
import html
import pathlib
import re
import sys
import urllib.request

import pypdf

HANDBOOK = "https://dmv.nv.gov/pdfforms/dlbook.pdf"
QUIZ = "https://dmv.nv.gov/dlquiz.htm"
STATUTE = "https://www.leg.state.nv.us/NRS/NRS-{}.html"
CHAPTERS = ["484B"]

scratch = pathlib.Path(sys.argv[1])
raw, text = scratch / "raw", scratch / "text"
raw.mkdir(parents=True, exist_ok=True)
text.mkdir(parents=True, exist_ok=True)


def download(url, name):
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0 (study-app)"})
    with urllib.request.urlopen(req, timeout=60) as res:
        (raw / name).write_bytes(res.read())
    return raw / name


reader = pypdf.PdfReader(download(HANDBOOK, "dlbook.pdf"))
for number, page in enumerate(reader.pages, 1):
    (text / f"page-{number}.txt").write_text(page.extract_text() or "", encoding="utf-8")

download(QUIZ, "dlquiz.htm")

for chapter in CHAPTERS:
    s = download(STATUTE.format(chapter), f"NRS-{chapter}.html").read_text("cp1252", errors="replace")
    s = re.sub(r"(?is)<(style|script).*?</\1>", "", s)
    s = html.unescape(re.sub(r"<[^>]+>", "", s))
    (text / f"NRS-{chapter}.txt").write_text(s, encoding="utf-8")

print(f"{len(reader.pages)} handbook pages and {len(CHAPTERS)} statute chapter(s) in {text}")
