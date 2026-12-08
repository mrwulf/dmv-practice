"""Build questions/nv/questions.json and check every cited quote against the source text.

Usage: python3 -I tools/nevada/build.py <repo> <scratch>   (run fetch.py first)
The first option of an authored question is the correct one; the app shuffles options.
"""
import hashlib
import html
import json
import pathlib
import re
import sys

HANDBOOK = "https://dmv.nv.gov/pdfforms/dlbook.pdf"
STATUTE = "https://www.leg.state.nv.us/NRS/NRS-{chapter}.html#NRS{chapter}Sec{section}"
TOPICS = {"signs", "speed", "right-of-way", "lanes", "parking", "sharing-road", "safe-driving",
          "alcohol", "licenses", "freeway", "rail-bus", "emergencies"}

repo, scratch = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
source_dir = repo / "questions" / "nv"
errors = []


def squash(s):
    """Compare letters and digits only: PDF extraction scatters spaces, bullets and hyphens."""
    return re.sub(r"[^a-z0-9]", "", s.lower())


def read_text(name):
    return squash((scratch / "text" / name).read_text(encoding="utf-8"))


def cite(row, where):
    if "nrs" in row:
        chapter, section = row["nrs"].split(".")
        found = squash(row["x"]) in read_text(f"NRS-{chapter}.txt")
        url = STATUTE.format(chapter=chapter, section=section)
        label = f"Nevada Revised Statutes {row['nrs']}, {row['s']}"
    else:
        found = squash(row["x"]) in read_text(f"page-{row['p']}.txt")
        url = f"{HANDBOOK}#page={row['p']}"
        label = f"Nevada Driver Handbook p. {row['p']}, {row['s']}"
    if not found:
        errors.append(f"{where}: quote not found in its source: {row['x']!r}")
    return {"sourceUrl": url, "sourceLabel": label, "sourceQuote": row["x"]}


def entry(row, question, options, answer, source, where):
    if row["t"] not in TOPICS:
        errors.append(f"{where}: unknown topic {row['t']}")
    key = re.sub(r"[^a-z0-9]+", " ", question.lower()).strip()
    out = {"id": "nv" + hashlib.sha1(key.encode()).hexdigest()[:8], "topic": row["t"], "question": question,
           "options": options, "answer": answer, "explanation": row["e"], "source": source}
    if "img" in row:
        out["image"], out["imageAlt"] = row["img"], row["alt"]
    out.update(cite(row, where))
    return out


bank = []

quiz = json.loads((source_dir / "dmv-quiz.json").read_text(encoding="utf-8"))
support = {r["n"]: r for r in json.loads((source_dir / "dmv-quiz-support.json").read_text(encoding="utf-8"))}
live = squash(html.unescape((scratch / "raw" / "dlquiz.htm").read_text(encoding="utf-8", errors="replace")))
for n, q in enumerate(quiz["questions"], 1):
    where = f"quiz question {n}"
    if squash(q["question"]) not in live:
        errors.append(f"{where}: no longer on {quiz['url']}")
    e = entry(support[n], q["question"], q["options"], q["answer"], "nv-dmv-quiz", where)
    e["originUrl"], e["originLabel"] = quiz["url"], quiz["label"]
    # "All of the above" and True/False only make sense in the DMV's own order.
    if any("of the above" in o.lower() for o in q["options"]) or q["options"] == ["True", "False"]:
        e["fixedOrder"] = True
    bank.append(e)

lines = (source_dir / "handbook-questions.jsonl").read_text(encoding="utf-8").splitlines()
for number, line in enumerate(lines, 1):
    if not line.strip():
        continue
    row = json.loads(line)
    source = "nv-statute" if "nrs" in row else "nv-handbook"
    bank.append(entry(row, row["q"], row["a"], 0, source, f"handbook-questions.jsonl line {number}"))

ids = [q["id"] for q in bank]
errors += [f"duplicate question id {i}" for i in sorted({i for i in ids if ids.count(i) > 1})]

if errors:
    sys.exit("\n".join(errors))
(source_dir / "questions.json").write_text(json.dumps(bank, indent=1, ensure_ascii=False) + "\n", encoding="utf-8")
counts = {t: sum(q["topic"] == t for q in bank) for t in sorted(TOPICS)}
print(f"wrote {len(bank)} questions: {counts}")
