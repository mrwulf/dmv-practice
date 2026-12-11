# Nevada question bank

`questions.json` is built by `tools/nevada/build.py`, not hand-edited. Edit the inputs, rebuild, then rebuild the app.

## Sources, most authoritative first

| Source | What we take | Cited in the app as |
|---|---|---|
| [Nevada Driver Handbook](https://dmv.nv.gov/pdfforms/dlbook.pdf), DMV 700, March 2024. The DMV says the knowledge test is based on it | Facts for 223 original questions, and support for all 25 quiz answers | Page number, section and a short quote |
| [Nevada DMV practice Class C quiz](https://dmv.nv.gov/dlquiz.htm) (retrieved 2026-12-08) | 25 questions, options and the DMV's answer key, copied as published | "Question from" link, plus the handbook support above |
| [Nevada Revised Statutes 484B](https://www.leg.state.nv.us/NRS/NRS-484B.html) | 2 questions on rules the handbook does not state | Section number and quote |

Not used: third-party practice-test sites (driving-tests.org, permittest.com and similar). Their question text is copyrighted and unlicensed, and they are not authoritative. A GitHub search on 2026-12-08 found no licensed Nevada question bank. No pictures are taken from the Nevada handbook, which has no reuse license; sign pictures are the ones already in `web/signs/`.

## Files

- `dmv-quiz.json`: the official quiz as published.
- `dmv-quiz-support.json`: for each quiz question `n`, its topic, explanation and handbook support.
- `handbook-questions.jsonl`: one original question per line. `a[0]` is the correct answer. `p` is the handbook page (printed and PDF page numbers match) or `nrs` the statute section, `s` the section name and `x` the supporting quote.

## Rebuild

```sh
uv run --no-project --with pypdf==5.9.0 python -I tools/nevada/fetch.py <scratch>
python3 -I tools/nevada/build.py . <scratch>
go test ./...
```

The build fails if a quote is no longer on its page or in its statute chapter, or if a quiz question has left the DMV's page. That is the signal that a source changed. It compares letters and digits only, and it does not check the quiz answer key, so after a source changes re-read the quiz answers too. A quote being present also does not prove the answer follows from it; review that by eye for new questions.

## Known gaps and judgment calls

- The handbook (March 2024) is older than some law. NRS 484B.363, amended in the 2025 special session, bans passing in school zones; the bank cites the statute for that. School-zone hours are not asked about because the handbook and statute word them differently. The full set of 2025 changes has not been reviewed.
- Fees are not asked about: the handbook says they change.
- Quiz question 1 says "stopping distance" quadruples when speed doubles; the handbook says braking distance. The DMV's answer is kept and the explanation uses the handbook's wording.
- Quiz question 25 says a blind pedestrian has the right-of-way "At all times"; one of its wrong options (guide dog or white cane) is also close to the handbook's wording. The DMV's answer is kept and the explanation mentions the cane or guide animal.
- "Speed limits" is a small category (the handbook says little about it).
