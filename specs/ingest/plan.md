# ingest: Implementation Plan

| | |
|---|---|
| **Module** | `ingest` |
| **Status** | Draft for review. **No implementation starts until the specs are approved.** |
| **Spec** | [spec.md](spec.md) |
| **Tests** | [testcases.md](testcases.md) |
| **Depends on** | [core](../core/plan.md) (model, store, people, config, cli) |

## 1. Approach

Build `ingest` as a pipeline of small, pure, individually testable stages, with the I/O (folder scan, store) at the two ends. The parsing and date logic are pure functions over strings, so most tests need no files. Work proceeds test-first in this order: **dates → line splitting → per-file parser → owner resolution → merge → pipeline → command**.

`ingest` is self-contained: it imports only `core`. Nothing else imports `ingest`, so the folder can be turned into a skill without touching other features.

## 2. Package layout (planned)

```
internal/ingest/
  command.go     registers `ingest`, flags, wires pipeline + report       (SP-ING-01, 02)
  scan/          discovery and file gate                                  (SP-ING-03..05)
  parse/
    preprocess   BOM, line endings, line numbering                        (SP-ING-07)
    frontmatter  YAML front matter                                        (SP-ING-08)
    meta         title, date, attendees, fallbacks                        (SP-ING-09..13)
    regions      excluded-region state machine                            (SP-ING-14)
    detect       task / ACTION / table detection                          (SP-ING-15..20)
    split        owner text, due phrase, description                      (SP-ING-21..23)
  dates/         expression grammar + resolver (pure)                     (SP-ING-24)
  resolve/       owner resolution against attendees and roster            (SP-ING-25)
  merge/         key, grouping, latest-wins derivation, IDs, orphaning,
                 overrides                                                (SP-ING-26..31)
  report/        text and JSON report, verbose trace                      (SP-ING-32, 33)
```

**Dependency rules inside `ingest`:** `dates` imports nothing from `ingest` (and may reuse core's strict ISO parser). `parse` imports `dates`. `resolve` imports core `people`. `merge` imports core `model` and `resolve`. `report` imports core `model` only. `command.go` is the only file that touches all of them.

## 3. Work breakdown

| Step | Work | Spec | Test cases |
|---|---|---|---|
| PL-ING-01 | Date-expression grammar and resolver, including flags and D-state handling | SP-ING-24 | TC-ING-090..136 |
| PL-ING-02 | Pre-processing (BOM, CRLF/CR) | SP-ING-07 | TC-ING-039, 040 |
| PL-ING-03 | Excluded-region state machine (fence, comment, blockquote, front matter) | SP-ING-14 | TC-ING-052..057 |
| PL-ING-04 | Front matter parsing and fallback on bad YAML | SP-ING-08 | TC-ING-023, 024, 036, 037 |
| PL-ING-05 | Meeting metadata: title, date formats, filename fallback, attendees, note record | SP-ING-09..13 | TC-ING-022..035, 038 |
| PL-ING-06 | Detection: task lines, `ACTION:`, tables, nesting, empty items | SP-ING-15..20 | TC-ING-041..060 |
| PL-ING-07 | Owner / due / description splitting | SP-ING-21..23 | TC-ING-061..082 |
| PL-ING-08 | File discovery, file gate, failure isolation, panic recovery per file | SP-ING-03..05 | TC-ING-007..021 |
| PL-ING-09 | Owner resolution (two-pass, roster, interim co-owner rule) | SP-ING-25 | TC-ING-140..154 |
| PL-ING-10 | Duplicate key, grouping, latest-wins item derivation | SP-ING-26..28 | TC-ING-160..191 |
| PL-ING-11 | ID allocation order for new items | SP-ING-29 | TC-ING-191, 196 |
| PL-ING-12 | Re-ingest: replace by file, orphaning, revival, idempotency (no-op detection) | SP-ING-30 | TC-ING-195..203, 210 |
| PL-ING-13 | Override application and sticky-done warning | SP-ING-31 | TC-ING-204, 205 |
| PL-ING-14 | Pipeline orchestration, single atomic save, lock handling | SP-ING-06 | TC-ING-206..209 |
| PL-ING-15 | Report (text, JSON), summary counts, verbose trace | SP-ING-32, 33 | TC-ING-215..222 |
| PL-ING-16 | Command wiring, argument and folder validation | SP-ING-01, 02 | TC-ING-001..006 |
| PL-ING-17 | Non-functional: performance benchmark, long-line handling, fuzz, determinism | SP-ING-34 | TC-ING-225..228 |
| PL-ING-18 | Golden-file test over the full corpus (§Corpus totals in testcases) | all | TC-ING-178, 215, 216 |

## 4. Design decisions

| ID | Decision | Rationale | Spec |
|---|---|---|---|
| DD-ING-1 | Two-phase run: parse every file first, then resolve owners and merge for the **whole store** | Owner resolution needs the full roster, and order-independence (FR-DUP-06) requires re-evaluating all occurrences, not only new ones. Volume (NFR-03) makes this cheap. | SP-ING-06, 25, 26 |
| DD-ING-2 | Persist occurrences in the store (not only items) | Needed to rebuild after roster changes, to replace a changed file's contribution, and to show history. | SP-ING-26, 30 |
| DD-ING-3 | Line-based scanner with an explicit region state machine, not a full Markdown AST | Only a few constructs matter (fences, comments, quotes, lists, tables). Avoids a heavy dependency. Must read lines of any length (use a reader without the default scanner line limit). | SP-ING-14, 34 |
| DD-ING-4 | Date resolver is a pure function `(expression, D, D-state) → (date?, flags)` | Makes every row of the date table a cheap unit test and keeps it independent of Today. | SP-ING-24 |
| DD-ING-5 | Key is computed from occurrence-derived owner identity only; overrides never alter it | Keeps manual `assign` and `done` attached to the item across re-ingests. | SP-ING-28, 31 |
| DD-ING-6 | Skip the save entirely when staged and loaded stores are equal | Gives true idempotency (no timestamp churn, no `.bak` rewrite). | SP-ING-30 |
| DD-ING-7 | Compute the file hash from raw bytes before pre-processing | A change in line endings counts as a change; re-ingest then yields the same items, which is harmless. | SP-ING-13, 30 |
| DD-ING-8 | YAML via `gopkg.in/yaml.v3` limited to front matter | Matches core DD-6; the only third-party library `ingest` needs. | SP-ING-08 |

## 5. Risks

| Risk | Mitigation |
|---|---|
| Rule interactions between owner splitting, due markers and description cleanup produce surprising text | Table-driven tests (TC-ING-061..082) built from real corpus lines; `--verbose` trace for diagnosis |
| Key changes after roster growth re-key items and break ID stability (CL-18) | Behaviour is documented and tested as a known limitation (TC-ING-206); resolution is a clarification, not a silent fix |
| Weekday and "next/end of" rules are easy to get wrong near week boundaries | Boundary rows in the date table (Fri→Mon, Sat, year rollover); property test: result weekday equals the requested weekday |
| Corpus counts (96 items, 119 occurrences) were derived by analysis and may differ slightly in the real implementation | The golden file is generated and **reviewed against requirement §3.8** before it is accepted; discrepancies are reported, not silently re-baselined |
| Large inputs (long lines, 5 MB files) | Streaming-safe line reading; size check before reading; fuzz and long-line tests |

## 6. Definition of done
- All TC-ING cases pass; core cases used by ingest (store, roster, config) pass.
- Every SP-ING item has at least one test (see coverage in testcases).
- Golden-file test over `notes/` passes and the golden file is reviewed.
- Performance test (TC-ING-225) meets NFR-03.
- Clarifications CL-02, CL-05, CL-09, CL-10, CL-11, CL-13..19 are answered or explicitly accepted as defaults.

## 7. Dependencies
- **Uses from `core`:** model types and flags, roster and `Match`, keyword lists, store load/save/lock/ID allocator, config (`ingest.max_file_bytes`), clock, error categories and exit codes, JSON helper, verbose plumbing.
- **Used by:** nothing. (Other features read the store that `ingest` writes.)
