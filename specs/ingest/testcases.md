# ingest: Test Cases

| | |
|---|---|
| **Module** | `ingest` |
| **Spec** | [spec.md](spec.md) |
| **Fixture** | The `notes/` sample corpus (36 entries: 35 `.md` + 1 `.txt`). "Synthetic" cases create small files in a temp folder. |
| **Conventions** | Empty store and `--today 2026-10-15` unless stated. "exit N" = process exit code. File names are shortened to their date prefix where unambiguous (e.g. `09-23` = `2026-09-23-standup.md`). |

**Corpus totals used below** (from analysis of the sample files; to be re-confirmed when the golden file is first generated): 35 candidate `.md` files → 33 ingested, 2 skipped · **119 occurrences** · **96 items** · 18 items with more than one occurrence · 84 `person`, 7 `ambiguous`, 3 `group`, 2 `unassigned`, 0 `unknown` owners · 23 occurrences merged away (119 − 96).

---

## A. Command and folder

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-001 | Missing folder | `ingest nope/` | exit 2; message names `nope/`; no store created | SP-ING-02 | FR-ING-02 |
| TC-ING-002 | Path is a file | `ingest notes/untitled.md` | exit 2; message says not a directory | SP-ING-02 | FR-ING-02 |
| TC-ING-003 | Unreadable folder | Folder with mode 000 (skipped when running as root or on Windows) | exit 2; message includes the OS reason | SP-ING-02 | FR-ING-02 |
| TC-ING-004 | Empty folder | Empty temp folder | stdout shows `0 files scanned`; exit 0; store not created | SP-ING-02 | FR-ING-02 |
| TC-ING-005 | Only non-Markdown files | Folder with only `a.txt` | Same as TC-ING-004 | SP-ING-02, 03 | FR-ING-01, FR-ING-02 |
| TC-ING-006 | Argument errors | `ingest`; `ingest a b`; `ingest --bogus x` | exit 2 each; ingest usage on stderr | SP-ING-01 | FR-CLI-03 |

## B. Discovery

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-007 | Corpus candidates | `ingest notes/` | 35 candidates scanned; `2026-09-19-offsite-draft.txt` not scanned; with `--verbose` it is listed as ignored (`not a .md file`); "Book the venue" is not stored | SP-ING-03 | FR-ING-01, AC-01 |
| TC-ING-008 | Extension case | `Notes.MD` containing one task | Treated as a candidate | SP-ING-03 | FR-ING-01 |
| TC-ING-009 | Non-recursive | `sub/inner.md` inside the folder | Ignored; not scanned | SP-ING-03 | FR-ING-01, Q-5 |
| TC-ING-010 | Deterministic order | Create 5 files in reverse name order | Report lists them in lexicographic name order | SP-ING-03 | FR-ING-03 |
| TC-ING-011 | Symlinks | Symlink to a valid `.md`; dangling symlink named `x.md` | The first is ingested; the second is skipped `unreadable: …` (CL-13) | SP-ING-03, 04 | FR-ING-01 |
| TC-ING-012 | Directory named like a file | A directory called `dir.md` | Ignored (`not a regular file`); no error | SP-ING-03 | FR-ING-01 |

## C. File gate and failure isolation

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-013 | Empty file | `2026-09-09-notes-final-v2.md` (0 bytes) | skipped, reason `empty file`; run continues | SP-ING-04 | FR-ING-05, AC-02 |
| TC-ING-014 | Whitespace-only | File containing `\n  \n\t` | skipped, `empty file` | SP-ING-04 | FR-ING-05 |
| TC-ING-015 | Binary file | `scratch.md` | skipped, `binary or invalid UTF-8`; no occurrences | SP-ING-04 | FR-ING-05, AC-02 |
| TC-ING-016 | Invalid UTF-8 without NUL | Bytes `# Meeting\n- [ ] A to b \xff\xfe` | skipped, `binary or invalid UTF-8` | SP-ING-04 | FR-ING-05 |
| TC-ING-017 | Too large | Config `ingest.max_file_bytes: 1000`; file of 2000 bytes | skipped, `file too large (2000 bytes > limit 1000)`; other files ingested | SP-ING-04 | FR-ING-05 |
| TC-ING-018 | Unreadable file | File with mode 000 (skipped as root / on Windows) | skipped, reason starts `unreadable:`; exit 0 | SP-ING-04 | FR-ING-04, FR-ING-05 |
| TC-ING-019 | Isolation across the corpus | `ingest notes/` | 2 skipped (013, 015); 33 ingested; exit 0; all other results as in later sections | SP-ING-05 | FR-ING-04, FR-ING-13, AC-02 |
| TC-ING-020 | Panic inside parsing | Test hook that panics while parsing one named file | That file is skipped, reason `internal error: …`; other files ingested; exit 0 | SP-ING-05 | FR-ING-04, NFR-05 |
| TC-ING-021 | File vanishes mid-run | Delete a candidate after the scan, before it is read | Skipped as `unreadable`; run continues | SP-ING-04, 05 | FR-ING-04 |

## D. Meeting metadata

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-022 | Heading style | `09-01` | Title `Quote portal kickoff`; date 2026-09-01; attendees Priya Nair, Rahul Mehta, Anita Desai, Sam Okafor | SP-ING-09, 10, 12 | FR-EXT-10..14 |
| TC-ING-023 | Front matter | `09-16-standup` | Title `Team standup`; date 2026-09-16; 3 attendees (Anita Desai, Lena Fischer, Meera Iyer) | SP-ING-08 | FR-EXT-02, AC-11 |
| TC-ING-024 | Front matter not scanned for tasks | `09-30-standup` | Title `Team standup`; date 2026-09-30; attendees Priya Nair, Sam Okafor, Karan Joshi; exactly 2 occurrences | SP-ING-08, 14 | FR-EXT-02, FR-EXT-23 |
| TC-ING-025 | Long date format | `09-09-qa-standup` (`9 September 2026`) | Date 2026-09-09 | SP-ING-10 | FR-EXT-11, AC-10 |
| TC-ING-026 | Weekday + long date | `09-14-onboarding-flow-design` (`Monday, 14 September 2026`) | Date 2026-09-14, no warning | SP-ING-10 | FR-EXT-11, AC-10 |
| TC-ING-027 | `Month D, YYYY` | Synthetic `Date: September 9, 2026` | Date 2026-09-09 | SP-ING-10 | FR-EXT-11 |
| TC-ING-028 | Weekday mismatch | Synthetic `Date: Tuesday, 14 September 2026` (a Monday) | Date 2026-09-14; warning `weekday 'Tuesday' does not match 2026-09-14` | SP-ING-10 | FR-EXT-11 |
| TC-ING-029 | Unparseable date | `10-03-sales-pipeline` (`sometime last week`) | Meeting date 2026-10-03 from file name; flag `meeting_date_inferred`; warning present | SP-ING-11 | FR-EXT-12, D-11, AC-12 |
| TC-ING-030 | No date anywhere | `untitled.md` | Date unknown; flag `meeting_date_unknown`; warning `no meeting date found`; still ingested | SP-ING-11 | FR-EXT-12, FR-ING-06, AC-03 |
| TC-ING-031 | Header and file name disagree | Synthetic `2026-09-01-x.md` with `Date: 2026-09-02` | Date 2026-09-02 (header wins); warning naming both | SP-ING-11 | FR-EXT-13 |
| TC-ING-032 | Impossible header date | Synthetic `2026-02-28-x.md` with `Date: 2026-02-30` | Treated as unparseable; date inferred 2026-02-28 with flag | SP-ING-10, 11 | FR-EXT-12 |
| TC-ING-033 | Missing title | `untitled.md` | Title `untitled`; warning `no title found; using file name` | SP-ING-09 | FR-EXT-10, AC-03 |
| TC-ING-034 | Missing attendees | `09-23-standup` | Empty attendee list; warning `no attendees listed`; file still ingested | SP-ING-12 | FR-EXT-14, AC-13 |
| TC-ING-035 | No items but attendees | Synthetic note with attendees and only prose | Reported `ingested`, `0 items`; exit 0; the attendees appear in the roster | SP-ING-13 | FR-ING-07, FR-EXT-15 |
| TC-ING-036 | Malformed front matter | Synthetic `---\ntitle: [unclosed\n---\n# Meeting: X\nDate: 2026-09-01\n- [ ] Sam to a` | Warning about invalid YAML; title `X` and date from headings; the task is ingested; not skipped | SP-ING-08 | FR-EXT-02 |
| TC-ING-037 | Unclosed front matter | Synthetic file starting with `---` and no second `---` | No front matter, no warning; tasks detected | SP-ING-08 | FR-EXT-02 |
| TC-ING-038 | `Date:` too far down | Synthetic note with `Date: 2026-09-05` at line 25 and file name `2026-09-01-x.md` | Header date ignored; date inferred from file name (pending CL-05) | SP-ING-10 | FR-EXT-11 |
| TC-ING-039 | CRLF | `10-02-finance-sync` vs. a copy converted to LF | Identical note record and occurrences; no raw line contains `\r` | SP-ING-07 | FR-EXT-01, AC-04 |
| TC-ING-040 | BOM and non-ASCII | A copy of `09-08` with a leading BOM; the file contains `—` | Same as without BOM; the dash does not appear in descriptions | SP-ING-07, 23 | FR-EXT-01 |

## E. Detecting action items

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-041 | Plain checklist | `09-01` | 4 occurrences, all open | SP-ING-15 | FR-EXT-20, FR-EXT-24 |
| TC-ING-042 | Checked boxes | `10-02`: `- [X] Karan to approve the Q4 cloud spend`; `09-08`: `- [x] Rahul to set up…` | Both checked (done), upper and lower case | SP-ING-15 | FR-EXT-24, AC-23 |
| TC-ING-043 | Other bullet markers | `10-02` (`* [ ] Sam…`, `+ [ ] Meera…`); offsite | Detected as `task` | SP-ING-15 | FR-EXT-20 |
| TC-ING-044 | Long messy note | `09-30-q4-offsite` | 9 occurrences: 7 `task`, 1 `action_line`, 1 `table_row`; completes without error; 431-character line handled | SP-ING-14..18 | FR-EXT-20..22, AC-22 |
| TC-ING-045 | Nested item | Offsite: `  - [ ] Karan to validate targets against the budget by Oct 5th` | Independent occurrence; Karan Joshi; due 2026-10-05; no parent stored | SP-ING-18 | FR-EXT-22, AC-22 |
| TC-ING-046 | Outside the "Action items" section | Offsite items under `## Morning…` and `## Afternoon…` | Detected | SP-ING-18 | FR-EXT-21 |
| TC-ING-047 | `ACTION:` line | Offsite `ACTION: Karan to circulate the offsite summary tomorrow`; synthetic lowercase `action: Sam to x` | Open; Karan Joshi; due 2026-10-01; the lowercase line also detected | SP-ING-16 | FR-EXT-20, AC-22 |
| TC-ING-048 | Table row | Offsite `\| Anita \| Refresh the brand kit \| 2026-10-09 \|` | Anita Desai; description `Refresh the brand kit`; due 2026-10-09; open; kind `table_row` | SP-ING-17 | FR-EXT-20, AC-22 |
| TC-ING-049 | Non-action table | Synthetic table with columns `Name \| Role` | No occurrences | SP-ING-17 | FR-EXT-20 |
| TC-ING-050 | Table with Status column | Synthetic action table, Status values `done`, `open`, `Complete` | Rows 1 and 3 checked, row 2 open (pending CL-09) | SP-ING-17 | FR-EXT-20 |
| TC-ING-051 | Table row without owner | Synthetic row with empty Owner | Unassigned occurrence | SP-ING-17 | FR-EXT-26 |
| TC-ING-052 | Blockquote excluded | `09-21-incident-review` | Exactly 4 occurrences; the quoted `> - [ ] Karan to refund…` is absent; the item `Karan to refund affected customers` comes from the action section, no due | SP-ING-14 | FR-EXT-23, AC-20 |
| TC-ING-053 | Code fence excluded | `10-09-security-review` | Exactly 4 occurrences; `Owner to remediate finding by <date>` absent | SP-ING-14 | FR-EXT-23, AC-21 |
| TC-ING-054 | HTML comment excluded | Same file: `<!-- - [ ] Sam to buy hardware tokens… -->` | Not an occurrence | SP-ING-14 | FR-EXT-23, AC-21 |
| TC-ING-055 | Multi-line comment; text after `-->` | Synthetic: a comment spanning 3 lines containing a task; then `--> - [ ] Sam to ok` on the closing line | The task inside the comment is excluded; `Sam to ok` is detected | SP-ING-14 | FR-EXT-23 |
| TC-ING-056 | Fence variants | Synthetic: `~~~` fence containing a task; unclosed ```` ``` ```` fence followed by tasks | Tasks inside the tilde fence excluded; tasks after an unclosed fence are excluded (it runs to end of file) | SP-ING-14 | FR-EXT-23 |
| TC-ING-057 | Table inside excluded region | Synthetic action table inside a code fence | No occurrences | SP-ING-14, 17 | FR-EXT-23 |
| TC-ING-058 | No action items | Synthetic discussion-only note | `0 items`; exit 0 | SP-ING-13 | FR-ING-07 |
| TC-ING-059 | No header at all | `untitled.md` | 2 occurrences (Sam, Priya); `no header, no date, no attendees` is not an item | SP-ING-15, 19 | FR-ING-06, AC-03 |
| TC-ING-060 | Look-alikes | Synthetic lines: `see [ ] in the doc`; `- [] Sam to x`; `- [ ]` (empty) | None detected; the empty item produces warning `line <n>: empty checklist item ignored` | SP-ING-15 | FR-EXT-20 |

## F. Splitting owner, task and due phrase

Each row is the text of a checklist line and its expected split.

| ID | Input line text | Owner text | Collaborator | Due phrase | Description | Spec | Req |
|---|---|---|---|---|---|---|---|
| TC-ING-061 | `Priya N. to send revised quote to Acme — by Friday` | `Priya N.` | | `by Friday` | `send revised quote to Acme` | SP-ING-21..23 | FR-EXT-30, 33 |
| TC-ING-062 | `@anita: audit colour contrast on the dashboard by Mon` | `@anita` | | `by Mon` | `audit colour contrast on the dashboard` | SP-ING-21 | FR-EXT-30 |
| TC-ING-063 | `Anita & Rahul to agree on the component API by Wednesday` | `Anita & Rahul` | | `by Wednesday` | `agree on the component API` | SP-ING-21 | FR-EXT-30 |
| TC-ING-064 | `Lena (with Priya) to collect user feedback on the prototype by 2026-09-25` | `Lena` | `Priya` | `by 2026-09-25` | `collect user feedback on the prototype` | SP-ING-21 | FR-EXT-30, FR-OWN-07 |
| TC-ING-065 | `Everyone to submit their Q4 goals by 7 Oct` | `Everyone` | | `by 7 Oct` | `submit their Q4 goals` | SP-ING-21 | FR-OWN-01 |
| TC-ING-066 | `Someone to update the CRM notes` | `Someone` | | none | `update the CRM notes` | SP-ING-21 | FR-OWN-01 |
| TC-ING-067 | `TBD to write the design-system changelog` | `TBD` | | none | `write the design-system changelog` | SP-ING-21 | FR-OWN-01 |
| TC-ING-068 | `Team to decide on the launch date` | `Team` | | none | `decide on the launch date` | SP-ING-21 | FR-OWN-01 |
| TC-ING-069 | `Sam to cut cloud costs by 10% — proposal by 2026-10-09` | `Sam` | | `by 2026-10-09` | `cut cloud costs by 10% — proposal` | SP-ING-22 | FR-EXT-31, AC-45 |
| TC-ING-070 | `Karan to freeze invoice edits from 9 Oct` | `Karan` | | none | `freeze invoice edits from 9 Oct` | SP-ING-22 | FR-EXT-32, D-10, AC-47 |
| TC-ING-071 | `Sam to schedule cutover for Saturday 10 Oct` | `Sam` | | none | `schedule cutover for Saturday 10 Oct` | SP-ING-22 | FR-EXT-32, AC-47 |
| TC-ING-072 | `Lena to schedule the quarterly business review for November` | `Lena` | | none | `schedule the quarterly business review for November` | SP-ING-22 | FR-EXT-32, AC-47 |
| TC-ING-073 | `Lena to run the customer survey, results due 15 October` | `Lena` | | `due 15 October` | `run the customer survey, results` | SP-ING-22 | FR-EXT-31 |
| TC-ING-074 | `Sam to snapshot the production DB before cutover` | `Sam` | | `before cutover` (unresolved) | `snapshot the production DB` | SP-ING-22 | FR-EXT-31, AC-46 |
| TC-ING-075 | `Everyone to review the prototype before the next review` | `Everyone` | | `before the next review` (unresolved) | `review the prototype` | SP-ING-22 | AC-46 |
| TC-ING-076 | `Karan to circulate the offsite summary tomorrow` | `Karan` | | `tomorrow` (bare) | `circulate the offsite summary` | SP-ING-22 | FR-EXT-31 |
| TC-ING-077 | `Sam to write the postmortem by EOD tomorrow` | `Sam` | | `by EOD tomorrow` | `write the postmortem` | SP-ING-22 | FR-EXT-31 |
| TC-ING-078 | `Meera to demo the portal to Acme on 2026-10-14` | `Meera` | | `on 2026-10-14` | `demo the portal to Acme` | SP-ING-22 | AC-48 |
| TC-ING-079 | `Meera to follow up on the demo` | `Meera` | | none | `follow up on the demo` | SP-ING-22 | FR-EXT-31 |
| TC-ING-080 | `Sam to run the dry-run migration on staging by 2026-09-22` | `Sam` | | `by 2026-09-22` (rightmost marker wins) | `run the dry-run migration on staging` | SP-ING-22 | FR-EXT-31 |
| TC-ING-081 | `Rahul to review Anita's PR by tomorrow` | `Rahul` (first ` to `; not Anita) | | `by tomorrow` | `review Anita's PR` | SP-ING-21 | FR-EXT-30 |
| TC-ING-082 | `Remember the milk` and `priya to send the deck` | none | | none | the whole text; both unassigned (CL-13 for the lowercase name) | SP-ING-19, 21 | FR-EXT-26 |

## G. Due-date resolution

D = meeting date. "Phrase" is the due phrase as written. Rule IDs refer to SP-ING-24.

| ID | D | Phrase | Resolved due | Flags | Rule | Req / AC |
|---|---|---|---|---|---|---|
| TC-ING-090 | 2026-09-01 (Tue) | `by Friday` | 2026-09-04 | | DR-06 | FR-DAT-01, AC-40 |
| TC-ING-091 | 2026-09-08 (Tue) | `by Friday` (from `… to Acme — by Friday`) | 2026-09-11 | | DR-06 | AC-40 |
| TC-ING-092 | 2026-09-01 | `by Thursday` | 2026-09-03 | | DR-06 | FR-DAT-01 |
| TC-ING-093 | 2026-09-02 (Wed) | `by tomorrow` | 2026-09-03 | | DR-09 | FR-DAT-01 |
| TC-ING-094 | 2026-09-03 (Thu) | `by 10 Sep` | 2026-09-10 | | DR-03 | AC-42 |
| TC-ING-095 | 2026-09-03 | `by Monday` | 2026-09-07 | | DR-06 | FR-DAT-01 |
| TC-ING-096 | 2026-09-03 | `by end of next week` | 2026-09-11 | `date_ambiguous` | DR-11 | AC-43 |
| TC-ING-097 | 2026-09-08 | `by Wed` | 2026-09-09 | | DR-06 | FR-DAT-01 |
| TC-ING-098 | 2026-09-14 (Mon) | `by Wed 16 Sep` | 2026-09-16 | | DR-05 | AC-42 |
| TC-ING-099 | 2026-09-14 | `by 18 Sep` | 2026-09-18 | | DR-03 | FR-DAT-01 |
| TC-ING-100 | 2026-09-14 | `by end of month` | 2026-09-30 | | DR-12 | AC-43 |
| TC-ING-101 | 2026-09-21 (Mon) | `by EOD tomorrow` | 2026-09-22 | | DR-09 | AC-41 |
| TC-ING-102 | 2026-09-24 (Thu) | `by 2 Oct` | 2026-10-02 | | DR-03 | FR-DAT-01 |
| TC-ING-103 | 2026-09-30 (Wed) | `by Oct 3rd` | 2026-10-03 | | DR-03 | AC-42 |
| TC-ING-104 | 2026-09-30 | `by Oct 5th` | 2026-10-05 | | DR-03 | FR-DAT-01 |
| TC-ING-105 | 2026-09-30 | `due 15 October` | 2026-10-15 | | DR-03 | AC-42 |
| TC-ING-106 | 2026-09-30 | `by mid-October` | 2026-10-15 | `date_approximate` | DR-14 | AC-44 |
| TC-ING-107 | 2026-09-30 | `by Friday` | 2026-10-02 | | DR-06 | FR-DAT-01 |
| TC-ING-108 | 2026-09-30 | `tomorrow` (bare) | 2026-10-01 | | DR-09 | AC-41 |
| TC-ING-109 | 2026-10-05 (Mon) | `by next Tuesday` | 2026-10-13 | `date_ambiguous` | DR-07 | AC-44 |
| TC-ING-110 | 2026-10-08 (Thu) | `by EOD` | 2026-10-08 | | DR-08 | AC-41 |
| TC-ING-111 | 2026-10-10 (Sat) | `by Tuesday` | 2026-10-13 | | DR-06 | AC-40 |
| TC-ING-112 | 2026-10-09 (Fri) | `by Monday` | 2026-10-12 | | DR-06 | FR-DAT-01 |
| TC-ING-113 | 2026-10-09 (Fri) | `by Friday` | 2026-10-16 (strictly after D; Q-1 default) | | DR-06 | FR-DAT-01, Q-1 |
| TC-ING-114 | 2026-10-06 | `on 2026-10-14` | 2026-10-14 | | DR-01 | AC-48 |
| TC-ING-115 | 2026-09-09 | `by 2026-02-30` | none (raw text `by 2026-02-30` kept) | `date_invalid` | DR-02 | FR-DAT-02 |
| TC-ING-116 | 2026-09-14 | `by Thu 16 Sep` (16 Sep is a Wednesday) | 2026-09-16 | `date_conflict` | DR-05 | FR-DAT-01 |
| TC-ING-117 | 2026-09-16 (Wed) | `by end of this week` | 2026-09-18 | `date_ambiguous` | DR-10 | FR-DAT-01 |
| TC-ING-118 | 2026-10-10 (Sat) | `by end of week` | 2026-10-10 (D itself) | `date_ambiguous` | DR-10 | FR-DAT-01 |
| TC-ING-119 | 2026-12-20 | `by 5 Jan` | 2027-01-05 (more than 60 days before D, so next year) | | DR-03 | FR-DAT-01 |
| TC-ING-120 | 2026-12-20 | `by 15 Dec` | 2026-12-15 (5 days before D, stays in year) | | DR-03 | FR-DAT-01 |
| TC-ING-121 | 2026-09-10 | `by 16 Sep 2026` | 2026-09-16 | | DR-04 | FR-DAT-01 |
| TC-ING-122 | 2026-09-10 | `by end of October` | 2026-10-31 | | DR-13 | FR-DAT-01 |
| TC-ING-123 | inferred 2026-10-03 (Sat) | `by Friday` (`10-03-sales-pipeline`) | 2026-10-09 | `date_inferred` | DR-17 | AC-12 |
| TC-ING-124 | inferred 2026-10-03 | `by next Tuesday` | 2026-10-06 | `date_ambiguous`, `date_inferred` | DR-07, DR-17 | FR-DAT-03 |
| TC-ING-125 | unknown (`untitled.md`) | `by Friday` | none (raw `by Friday` kept) | `date_unresolved` | DR-16 | AC-46 |
| TC-ING-126 | unknown | `by 2026-10-09` | 2026-10-09 | | DR-01 | FR-DAT-01 |
| TC-ING-127 | unknown | `by 10 Sep` | none | `date_unresolved` | DR-16 (CL-16) | FR-DAT-01 |
| TC-ING-128 | 2026-10-12 (Mon) | `by Wednesday` | 2026-10-14 | | DR-06 | FR-DAT-01 |
| TC-ING-129 | 2026-09-01 | `by Friday afternoon` | no due value | | grammar (full match) | CL-13 |
| TC-ING-130 | 2026-09-01 | `by 10%` | no due value | | SP-ING-22 step 5 | AC-45 |
| TC-ING-131 | 2026-09-01 | `BY FRIDAY` | 2026-09-04 | | DR-06 | FR-DAT-01 |
| TC-ING-132 | 2026-09-29 | `before cutover` | none (raw `before cutover` kept) | `date_unresolved` | DR-15 | AC-46 |
| TC-ING-133 | 2026-09-29 (Tue) | `before 9 Oct` (literal reading of the `before` marker) | 2026-10-09 | | DR-03 | FR-EXT-31 |
| TC-ING-134 | 2026-09-29 | `from 9 Oct`, `for Saturday 10 Oct`, `for November` | no due value for any | | SP-ING-22 step 5 | FR-EXT-32, AC-47 |
| TC-ING-135 | any | Table `Due` cell `2026-10-09`; cell `TBD`; no Due column | 2026-10-09; none + `date_unresolved`; extraction runs on the Action cell | | SP-ING-17 | FR-EXT-20, CL-09 |
| TC-ING-136 | 2026-09-01 | Run the same input with `--today 2026-01-01` and `--today 2030-01-01` | Identical resolved dates (resolution never reads Today) | | SP-ING-24 | NFR-04 |

## H. Owner resolution

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-140 | Attendees disambiguate | `09-03` (attendees include Priya Shah and Rahul Verma only) vs `09-01` (Priya Nair, Rahul Mehta) | `09-03`: Priya → Priya Shah, Rahul → Rahul Verma. `09-01`: Priya → Priya Nair, Rahul → Rahul Mehta. No `owner_inferred_from_roster` | SP-ING-25 | FR-OWN-02, AC-30 |
| TC-ING-141 | Surname initial | `09-29`: `Priya S. to run…`, `Priya N. to notify…` (both Priyas attend) | Priya Shah; Priya Nair | SP-ING-25 | FR-OWN-02, AC-31 |
| TC-ING-142 | The seven ambiguous lines | Whole corpus | Exactly these items are `ambiguous` with `owner_ambiguous`: Priya `{Nair, Shah}` for *sign off the cutover checklist* (09-17), *own the hiring plan for the two QA roles* (09-30), *circulate the go/no-go summary* (10-08), *send the slides* (untitled); Rahul `{Mehta, Verma}` for *rebase the feature branch* (09-23), *prepare the architecture overview* (09-30), *review Anita's PR* (10-07). None is guessed | SP-ING-25 | FR-OWN-04, D-8, AC-32 |
| TC-ING-143 | Roster fallback | `09-23`: `Sam to rotate the staging credentials`; no attendee list | Sam Okafor, flag `owner_inferred_from_roster` | SP-ING-25 | FR-OWN-02, FR-OWN-03, AC-13 |
| TC-ING-144 | Name not among attendees | Synthetic: attendees `Anita Desai`; line `Sam to review`; roster has Sam Okafor from other notes | Sam Okafor + `owner_inferred_from_roster` | SP-ING-25 | FR-OWN-02 |
| TC-ING-145 | Handle form | `09-18`: `@anita: audit colour contrast…` | Anita Desai | SP-ING-25 | FR-OWN-06, AC-33 |
| TC-ING-146 | Co-owners | `09-18`: `Anita & Rahul to agree on the component API…` (attendees contain Rahul Mehta only) | Owner kind `person` = Anita Desai + Rahul Mehta | SP-ING-25 | FR-OWN-01, AC-33 |
| TC-ING-147 | Collaborator | `09-18`: `Lena (with Priya) to collect user feedback…` | Owner Lena Fischer; collaborators = Priya Nair; key unaffected | SP-ING-25 | FR-OWN-07, AC-33 |
| TC-ING-148 | Ambiguous collaborator | Synthetic: both Priyas attend; `Lena (with Priya) to x` | Collaborator not stored; warning `collaborator 'Priya' not resolved` | SP-ING-25 | FR-OWN-07 |
| TC-ING-149 | Unassigned owners | `09-10` `Someone…`, `09-18` `TBD…` | Both kind `unassigned`; description kept | SP-ING-25 | FR-OWN-01, AC-34 |
| TC-ING-150 | Group owners | `09-18` `Everyone to review…`; `09-30` `Everyone to submit…`; `10-01` `Team to decide…` | 3 items, kind `group`, keyword preserved as written | SP-ING-25 | FR-OWN-01, D-6, AC-34 |
| TC-ING-151 | Unknown name | Synthetic: `Alex to book the room`, Alex not in any roster | Kind `unknown`, flag `owner_unknown`, owner text `Alex` | SP-ING-25 | FR-OWN-05 |
| TC-ING-152 | Co-owner partly ambiguous (interim) | Synthetic: both Priyas attend; `Anita & Priya to x` | Kind `ambiguous`, `owner_ambiguous`, warning `co-owner list is partly unresolved` (pending CL-17) | SP-ING-25 | FR-OWN-04 |
| TC-ING-153 | Roster independent of file order | Ingest `09-23` alone, then the rest, vs. all at once | Final **non-orphaned** items have identical keys and content (IDs may differ, CL-02) | SP-ING-25, 26 | FR-DUP-06 |
| TC-ING-154 | Roster follows re-ingested attendees | Change one note's attendee list and re-ingest | Roster-dependent owners re-resolve on that run | SP-ING-25 | FR-EXT-15, FR-OWN-02 |

## I. Merging duplicates

Expected merged state for each multi-occurrence item (Today-independent; "due" is the stored due date). *Source* dates are meeting dates (MM-DD).

| ID | Item (owner: task) | Occurrences | Expected state | Expected due | Spec | Req / AC |
|---|---|---|---|---|---|---|
| TC-ING-160 | Priya Nair: send (the) revised quote to Acme | 09-01, 09-08, 09-15 | done | 2026-09-11 | SP-ING-27, 28 | FR-DUP-02..04, AC-50 |
| TC-ING-161 | Rahul Mehta: set up the staging environment | 09-01, 09-08 | done | 2026-09-08 | SP-ING-27 | AC-50 |
| TC-ING-162 | Sam Okafor: confirm cloud budget with finance | 09-01, 09-15, 09-22 | done | 2026-09-18 | SP-ING-27 | AC-50 |
| TC-ING-163 | Karan Joshi: export last quarter invoices | 09-03, 09-17 | done | 2026-09-10 | SP-ING-27 | AC-50 |
| TC-ING-164 | Rahul Verma: review the schema mapping doc | 09-03, 09-17 | open | 2026-09-07 | SP-ING-27 | AC-50 |
| TC-ING-165 | Anita Desai: share updated wireframes | 09-15, 09-22 | open | 2026-09-24 | SP-ING-27 | AC-50 |
| TC-ING-166 | Rahul Mehta: fix the pagination bug | 09-15, 09-22 | open | 2026-09-23 | SP-ING-27 | AC-50 |
| TC-ING-167 | Meera Iyer: book the renewal call with Acme's CTO | 09-10, 09-28, 10-14 | done | 2026-09-30 | SP-ING-27 | AC-50 |
| TC-ING-168 | Anita Desai: finalise the welcome-email copy | 09-14, 09-24, 10-05 | done | 2026-09-25 | SP-ING-27 | AC-50 |
| TC-ING-169 | Priya Shah: write acceptance tests for the signup flow | 09-14, 09-24 | done | 2026-09-18 | SP-ING-27 | AC-50 |
| TC-ING-170 | Rahul Verma: estimate (the) SSO work | 09-14, 09-24 | open | 2026-09-28 | SP-ING-27 | AC-50 |
| TC-ING-171 | Lena Fischer: collect 5 customer quotes for the landing page | 09-14, 09-24 | open | 2026-10-02 | SP-ING-27 | AC-50 |
| TC-ING-172 | Meera Iyer: send Acme the procurement form | 09-22, 10-01 | done | 2026-09-25 | SP-ING-27 | AC-50 |
| TC-ING-173 | Karan Joshi: approve the Q4 cloud spend | 09-30 (standup), 10-02 | done | 2026-10-02 | SP-ING-27 | AC-50 |
| TC-ING-174 | Priya Nair: notify customers about the maintenance window | 09-29, 10-08 | done | 2026-10-05 | SP-ING-27 | AC-50 |
| TC-ING-175 | Karan Joshi: freeze invoice edits from 9 Oct | 09-29, 10-08 | open | none | SP-ING-27 | AC-50 |
| TC-ING-176 | Rahul Mehta: deploy the beta to staging | 10-01, 10-06, 10-13 | done | 2026-10-07 | SP-ING-27 | AC-50 |
| TC-ING-177 | Priya Nair: prepare the renewal one-pager | 09-28, 10-14 | open | 2026-10-02 | SP-ING-27 | AC-50 |

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-178 | Whole-corpus totals | `ingest notes/` | 119 occurrences → 96 items; exactly 18 items with >1 occurrence (TC-160..177); `Karan to refund affected customers` is a single-occurrence open item with no due | SP-ING-26 | FR-DUP-02, AC-50 |
| TC-ING-179 | Near-duplicates stay separate | Corpus | Separate items for: `share first wireframes` (09-01) vs `share updated wireframes`; `fix the top three critical bugs` vs `fix the pagination bug`; `pull Acme's usage report…` vs `share the usage report with Meera`; `Someone to update the CRM notes` vs `Lena to update the Acme account notes` | SP-ING-28 | FR-DUP-05, AC-51 |
| TC-ING-180 | Done-only items | Corpus | `Karan to revoke access for the two ex-contractors` and `Lena to update the Acme account notes` are stored `done` | SP-ING-27 | AC-52 |
| TC-ING-181 | Key normalisation | Synthetic descriptions `Send the revised quote`, `send revised quote.`, `SEND  A revised QUOTE` for the same owner; `Acme's CTO` vs `Acme s CTO` | One item each | SP-ING-28 | FR-DUP-01 |
| TC-ING-182 | Same text, different owners | Synthetic: `Priya Nair to send slides` and `Priya Shah to send slides` | Two items | SP-ING-28 | FR-DUP-01 |
| TC-ING-183 | Duplicate inside one file | Synthetic: the same line twice in one file | One item, two occurrences | SP-ING-26 | FR-DUP-02 |
| TC-ING-184 | Latest unchecked reopens | Synthetic: note A `[x]`, later note B `[ ]` (same key) | Item `open` (Q-3 default) | SP-ING-27 | FR-DUP-04, Q-3 |
| TC-ING-185 | Unknown date never overrides | Synthetic: dated note with `[x]`; undated note with `[ ]` | Item stays `done` | SP-ING-27 | FR-DUP-04 |
| TC-ING-186 | Same-date tie | Two notes with the same date, `a.md` `[ ]`, `b.md` `[x]` | `b.md` is later → `done` | SP-ING-27 | FR-DUP-04 |
| TC-ING-187 | Missing due does not erase | Occurrence 1 has a due date; occurrence 2 has none | Item keeps occurrence 1's due | SP-ING-27 | FR-DUP-03 |
| TC-ING-188 | Unresolved due vs resolved | Occurrence 1 resolved; later occurrence `before cutover` | Item keeps the resolved due; if only the unresolved one exists, due = none with `date_unresolved` and raw text kept | SP-ING-27 | FR-DUP-03, FR-DAT-02 |
| TC-ING-189 | Description from the latest occurrence | `Priya` quote item (TC-160): 09-01 vs 09-15 wording | Description matches the 09-15 occurrence (pending CL-10) | SP-ING-27 | FR-DUP-03 |
| TC-ING-190 | Order independence | Ingest the corpus in three batches in different orders vs. one run | Same non-orphaned items, same state and due per key (IDs may differ) | SP-ING-26, 29 | FR-DUP-06 |
| TC-ING-191 | ID numbering within a run | Fresh store, corpus | IDs 1..96 follow (earliest meeting date, file path, line); repeating on a fresh store gives the same IDs | SP-ING-29 | FR-ID-01, NFR-04 |

## J. Re-ingest, orphaning, idempotency, overrides

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-195 | Idempotent | `ingest notes/` twice | 2nd report: `0 new, 0 updated, 96 unchanged`; store bytes unchanged; `.bak` unchanged | SP-ING-30 | FR-ING-09, AC-05 |
| TC-ING-196 | IDs stable | Run twice; then add one new note | Existing IDs unchanged; new items get IDs above the previous maximum | SP-ING-26, 29 | FR-ID-01 |
| TC-ING-197 | Changed due date | Edit `by Friday` to `by Monday` in one note and re-ingest | Same item ID; due changes; report `1 updated` | SP-ING-30 | FR-ING-10 |
| TC-ING-198 | Task removed from a note | Delete a line unique to one note, re-ingest | The item is `orphaned`; listed in the report with ID; default `list` hides it | SP-ING-30 | FR-ING-10 |
| TC-ING-199 | Task reworded | Change the wording of a unique line | Old item orphaned, new item created | SP-ING-30 | FR-ING-10 |
| TC-ING-200 | Orphan not orphaned when another file has it | Remove a line that also appears in a second note | Item stays active, one fewer occurrence | SP-ING-30 | FR-ING-10 |
| TC-ING-201 | Revival | Restore the removed line and re-ingest | Item un-orphaned, same ID | SP-ING-30 | FR-ING-10 |
| TC-ING-202 | File removed from the folder | Delete a note file, re-ingest the folder | Its items unchanged; nothing orphaned (Q-4 default) | SP-ING-30 | Q-4 |
| TC-ING-203 | Previously ingested file now empty | Truncate a note to 0 bytes, re-ingest | File reported `skipped` with `empty file`; warning `previously ingested; stored items retained`; items unchanged (CL-19) | SP-ING-30 | FR-ING-10 |
| TC-ING-204 | Manual done is sticky | After ingest, mark the item of TC-164 (`Rahul Verma: review the schema mapping doc`) done via the `done` command; re-ingest | Item stays `done`, completion source `cli`; warning `item #<id> was marked done manually but … still shows it open`; no reopen | SP-ING-31 | FR-DON-04, AC-53 |
| TC-ING-205 | Manual owner is sticky | Assign an ambiguous item (`done` module); re-ingest | Effective owner remains the assigned person; no duplicate item is created; owner flags cleared | SP-ING-31 | FR-OWN-08 |
| TC-ING-206 | Roster change re-keys (current limitation) | Ingest only `09-23`, then ingest the whole corpus | Items from the first run that had `unknown` owners are orphaned and new items created; default `list` shows only active items (documents CL-18) | SP-ING-26 | FR-ID-01, CL-18 |
| TC-ING-207 | Atomic persistence failure | Store directory read-only during the save | exit 1; store content unchanged; no temp file; no success report | SP-ING-06 | FR-ING-11, AC-66 |
| TC-ING-208 | Partial run is not saved | Test hook fails the save after staging | Nothing from this run is visible on the next `list` | SP-ING-06 | FR-ING-11 |
| TC-ING-209 | Lock held | Another process holds the store lock for > 5 s | exit 1 `store is locked…`; folder not parsed into the store | SP-ING-06 | NFR-STO-06 |
| TC-ING-210 | `last_ingested` stability | Re-ingest an unchanged file; then a changed one | Updated only for the changed file | SP-ING-30 | FR-ING-09 |

## K. Report, exit codes and trace

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-ING-215 | Corpus summary | `ingest notes/` | `Files: 35 scanned, 33 ingested, 2 skipped`; `Items: 96 new, 0 updated, 0 unchanged, 23 merged`; flagged: 7 ambiguous owner, 2 unassigned | SP-ING-32 | FR-ING-12 |
| TC-ING-216 | Per-file lines | Same run | One line per candidate in name order with status and item count; `scratch.md` and `2026-09-09-notes-final-v2.md` show `skipped` plus the reason; `untitled.md` shows its 3 warnings; a zero-item file shows `0 items` | SP-ING-32 | FR-ING-12, AC-02, AC-03 |
| TC-ING-217 | Warnings on stderr | Same run, stdout and stderr captured separately | Warnings appear on stderr; the report on stdout | SP-ING-32 | FR-CLI-04 |
| TC-ING-218 | Orphans reported | After TC-ING-198 | Report lists the orphaned item ID and description | SP-ING-32 | FR-ING-10 |
| TC-ING-219 | `--json` | `ingest notes/ --json` | stdout is one valid JSON document with `files`, `summary`, `orphaned`; snake_case keys; no human text on stdout | SP-ING-32 | FR-CLI-05 |
| TC-ING-220 | Exit codes | Skipped files present; invalid folder; persistence failure | 0; 2; 1 | SP-ING-32 | FR-ING-13, FR-CLI-06 |
| TC-ING-221 | Verbose trace | `ingest notes/ --verbose` | stderr has `trace: 2026-09-21-incident-review.md:<n>: excluded (blockquote)`, `…: action item (task)`, and lines such as `due: 'by Friday' -> 2026-09-04 (DR-06)` and `owner: 'Rahul' -> ambiguous {Rahul Mehta, Rahul Verma}` | SP-ING-33 | NFR-09 |
| TC-ING-222 | No trace by default | `ingest notes/` | No `trace:` lines | SP-ING-33 | NFR-09 |

## L. Non-functional

| ID | Scenario | Input / setup | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-ING-225 | Performance | 1,000 generated notes of up to 100 KB each (corpus-style content) | Run completes in under 5 s on the reference machine | SP-ING-34 | NFR-03 |
| TC-ING-226 | Very long line | Synthetic note with a single 200 KB line plus a valid task | Parsed without error; the task detected | SP-ING-34 | NFR-05 |
| TC-ING-227 | Fuzz | Each corpus file truncated at 20 random positions, plus random byte noise | Every file ends `ingested` or `skipped`; no panic; exit 0 | SP-ING-05, 34 | NFR-05 |
| TC-ING-228 | Determinism | Run the corpus twice into two fresh stores, with the files copied in different orders | Byte-identical stores and identical report text | SP-ING-34 | NFR-04 |

---

## Coverage

| Spec item | Test cases |
|---|---|
| SP-ING-01 | TC-ING-006 |
| SP-ING-02 | TC-ING-001..005 |
| SP-ING-03 | TC-ING-005, 007..012 |
| SP-ING-04 | TC-ING-011, 013..018, 021 |
| SP-ING-05 | TC-ING-019, 020, 021, 227 |
| SP-ING-06 | TC-ING-207..209 |
| SP-ING-07 | TC-ING-039, 040 |
| SP-ING-08 | TC-ING-023, 024, 036, 037 |
| SP-ING-09 | TC-ING-022, 033 |
| SP-ING-10 | TC-ING-022, 025..028, 032, 038 |
| SP-ING-11 | TC-ING-029..032 |
| SP-ING-12 | TC-ING-022, 034 |
| SP-ING-13 | TC-ING-035, 058 |
| SP-ING-14 | TC-ING-024, 044, 052..057 |
| SP-ING-15 | TC-ING-041..043, 059, 060 |
| SP-ING-16 | TC-ING-047 |
| SP-ING-17 | TC-ING-048..051, 057, 135 |
| SP-ING-18 | TC-ING-044..046 |
| SP-ING-19 | TC-ING-059, 082 |
| SP-ING-20 | TC-ING-039, 044, 047, 048 (occurrence fields); store round-trip in core TC-CORE-02 |
| SP-ING-21 | TC-ING-061..068, 081, 082 |
| SP-ING-22 | TC-ING-069..080, 130, 134 |
| SP-ING-23 | TC-ING-061..069, 073, 074, 077 |
| SP-ING-24 | TC-ING-090..136 |
| SP-ING-25 | TC-ING-140..154 |
| SP-ING-26 | TC-ING-153, 178, 183, 190, 206 |
| SP-ING-27 | TC-ING-160..177, 180, 184..189 |
| SP-ING-28 | TC-ING-179, 181, 182 |
| SP-ING-29 | TC-ING-190, 191, 196 |
| SP-ING-30 | TC-ING-195..203, 210 |
| SP-ING-31 | TC-ING-204, 205 |
| SP-ING-32 | TC-ING-215..220 |
| SP-ING-33 | TC-ING-221, 222 |
| SP-ING-34 | TC-ING-225..228 |
| SP-ING-35 | (deferred; no tests) |

### Acceptance criteria assigned to this module
AC-01 → 007 · AC-02 → 013, 015, 019 · AC-03 → 030, 033, 059 · AC-04 → 039 · AC-05 → 195 · AC-10 → 025, 026 · AC-11 → 023 · AC-12 → 029, 123 · AC-13 → 034, 143 · AC-20 → 052 · AC-21 → 053, 054 · AC-22 → 044, 045, 047, 048 · AC-23 → 042 · AC-30 → 140 · AC-31 → 141 · AC-32 → 142 · AC-33 → 145..147 · AC-34 → 149, 150 · AC-40..48 → section G · AC-50 → 160..178 · AC-51 → 179 · AC-52 → 180 · AC-53 → 204 · AC-66 → 207.
