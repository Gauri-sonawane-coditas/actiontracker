# actiontrack: Requirements Specification

| | |
|---|---|
| **Document status** | Draft v1.0, for review |
| **Date** | 2026-12-01 |
| **Method** | Specification-Driven Development (SDD), step 1: requirements |
| **Implementation target** | Go (single static binary) |
| **Source of evidence** | `notes/` sample corpus (36 files), analysed in full |

Requirement keywords follow RFC 2119: **MUST**, **SHOULD**, **MAY**. Every requirement has an ID (e.g. `FR-ING-07`) so the design, tests and code can trace back to it.

---

## 1. Problem and goals

Our team keeps meeting notes as Markdown files. Action items written in those notes get lost, and follow-up emails go out late or not at all.

`actiontrack` is a command-line tool that:

1. **ingests** a folder of meeting notes and extracts meeting metadata and action items,
2. **tracks** each action item's status (open / overdue / done),
3. **lists** items with filters,
4. **marks** items done, and
5. **prepares follow-up email drafts** per owner. A human reviews each draft and sends it. The tool never sends email.

### 1.1 Goals
- G1. No action item written in a note is silently lost. Anything that cannot be parsed cleanly is reported, not dropped.
- G2. The same task carried across several meetings is tracked as **one** item.
- G3. Relative deadlines ("by Friday") become calendar dates, and any guesswork is visible to the user.
- G4. Owners are identified correctly even when two people share a first name. When the owner cannot be determined, the tool says so instead of guessing.
- G5. A malformed file never aborts an ingest run.
- G6. Email is never sent automatically.

### 1.2 Non-goals (v1)
- Inferring completion from prose (e.g. "Staging environment is now up"). Only checkboxes and the `done` command change status.
- Fuzzy or semantic duplicate detection. Merging is deterministic (see §7).
- Editing the source Markdown files. The notes are read-only input.
- Sending email, managing calendars, or syncing with external task trackers.
- Recursive folder traversal (see §10 Q-5).

---

## 2. Glossary

| Term | Meaning |
|---|---|
| **Note / meeting file** | One `.md` file in the ingested folder. |
| **Meeting date (D)** | The date the meeting took place. All relative due dates are resolved against D. |
| **Occurrence** | One appearance of an action item in one note (a single line or table row). |
| **Action item** | The tracked entity. One or more occurrences merged by the duplicate key (§7). |
| **Roster** | The set of known people, built from every attendee list seen across ingested notes. |
| **Owner** | The person (or people) responsible for an item. Can also be *group*, *unassigned* or *ambiguous* (§6). |
| **Flag** | A machine-readable marker that a value was inferred or is uncertain, e.g. `date_inferred`, `owner_ambiguous`. |
| **Today** | The current local date, or the override from `--today` / `ACTIONTRACK_TODAY`. |

---

## 3. Sample corpus analysis

This section records what the 36 sample files actually contain. The requirements in later sections derive from these observations.

### 3.1 Inventory

| Category | Count | Files |
|---|---|---|
| Well-formed notes, heading style | 28 | most `2026-09-*` / `2026-10-*` files |
| Well-formed notes, YAML front-matter style | 2 | `2026-09-16-standup.md`, `2026-09-30-standup.md` |
| Notes with partial or bad metadata | 3 | `2026-09-23-standup.md` (no attendees), `2026-10-03-sales-pipeline.md` (date = "sometime last week"), `untitled.md` (no header at all) |
| Empty file | 1 | `2026-09-09-notes-final-v2.md` (0 bytes) |
| Binary / corrupt file | 1 | `scratch.md` (NUL bytes, PNG signature, invalid UTF-8) |
| Non-Markdown file | 1 | `2026-09-19-offsite-draft.txt` (contains a checklist item, but must be ignored) |

So there are 35 `.md` files and 1 `.txt` file. Of the `.md` files, 33 are parseable and 2 must be skipped.

### 3.2 Meeting-note formats

**Format A: heading style** (the dominant format)
```markdown
# Meeting: Quote portal kickoff
Date: 2026-09-01
Attendees: Priya Nair, Rahul Mehta, Anita Desai, Sam Okafor

## Discussion
...
## Action items
- [ ] Priya to send the revised quote to Acme by Friday
```

**Format B: YAML front matter** (`2026-09-16-standup.md`, `2026-09-30-standup.md`)
```markdown
---
title: Team standup
date: 2026-09-16
attendees: [Anita Desai, Lena Fischer, Meera Iyer]
---
## Discussion
...
```

**Format C: free-form / long** (`2026-09-30-q4-offsite.md`): several `##` sections, long paragraphs, action items scattered outside the `## Action items` section, mixed bullet markers, a nested sub-item, a Markdown table of actions, and an `ACTION:` line.

**Format D: no structure** (`untitled.md`): only checklist lines and a trailing comment, with no title, date or attendees.

### 3.3 Meeting dates

| Representation | Example | Files |
|---|---|---|
| ISO `YYYY-MM-DD` after `Date:` | `Date: 2026-09-01` | most |
| ISO in front matter | `date: 2026-09-16` | 2 front-matter files |
| Long form, day first | `Date: 9 September 2026` | `2026-09-09-qa-standup.md` |
| Weekday + long form | `Date: Monday, 14 September 2026` | `2026-09-14-onboarding-flow-design.md` |
| Unparseable text | `Date: sometime last week` | `2026-10-03-sales-pipeline.md` |
| Missing | (none) | `untitled.md` |

Every dated file name starts with `YYYY-MM-DD-`, and in all parseable cases the filename date matches the header date. That makes the filename a usable **fallback**, but not a reliable one: "sometime last week" suggests the meeting happened before 2026-10-03.

Some meetings fall on weekends (`2026-10-03`, `2026-10-10` are Saturdays). The tool must not assume meetings happen on weekdays.

### 3.4 Attendees

- `Attendees:` comma-separated full names (Format A).
- `attendees: [a, b, c]` YAML flow list (Format B).
- Missing entirely: `2026-09-23-standup.md`, `untitled.md`.
- Across the corpus the roster is 9 people: **Priya Nair, Priya Shah, Rahul Mehta, Rahul Verma**, Anita Desai, Sam Okafor, Karan Joshi, Meera Iyer, Lena Fischer.
- **Two first-name collisions:** Priya (Nair / Shah) and Rahul (Mehta / Verma).

### 3.5 How action items are written

| Pattern | Example | Where |
|---|---|---|
| Unchecked task, `-` bullet | `- [ ] Rahul to fix the pagination bug` | everywhere |
| Checked task, lower-case x | `- [x] Rahul to set up the staging environment` | many |
| Checked task, upper-case X | `- [X] Karan to approve the Q4 cloud spend` | `2026-10-02-finance-sync.md` |
| `*` and `+` bullets | `* [ ] Lena to run the customer survey…` | offsite, finance sync |
| Nested (indented) task | `  - [ ] Karan to validate targets…` | offsite |
| Outside the "Action items" section | items under `## Morning…`, `## Afternoon…` | offsite |
| Markdown table row | `\| Anita \| Refresh the brand kit \| 2026-10-09 \|` | offsite |
| `ACTION:` prefix line | `ACTION: Karan to circulate the offsite summary tomorrow` | offsite |
| `@mention` owner | `- [ ] @anita: audit colour contrast…` | design review |
| Em dash before the due phrase | `…to Acme — by Friday` | `2026-09-08`, `2026-10-02` |

**Lines that look like tasks but are not** (must be excluded):

| Construct | Example | File |
|---|---|---|
| Blockquote | `> - [ ] Karan to refund affected customers by Friday` (the note says it is "not an agreed action") | `2026-09-21-incident-review.md` |
| Fenced code block | ```` ``` ```` … `- [ ] Owner to remediate finding by <date>` | `2026-10-09-security-review.md` |
| HTML comment | `<!-- - [ ] Sam to buy hardware tokens… (cut from the agenda, not agreed) -->` | `2026-10-09-security-review.md` |
| Non-`.md` file | `- [ ] Book the venue` | `2026-09-19-offsite-draft.txt` |

### 3.6 Owners

| Pattern | Example | Interpretation |
|---|---|---|
| First name | `Priya to …` | Resolve against that meeting's attendees, then the roster |
| First name + initial | `Priya N. to …`, `Priya S. to …` | Disambiguates by surname initial |
| `@handle:` | `@anita: audit…` | First name, case-insensitive |
| Two owners | `Anita & Rahul to agree on…` | Co-owned item |
| Owner + collaborator | `Lena (with Priya) to collect…` | Owner = Lena; Priya is a collaborator, not an owner |
| Group | `Everyone to…`, `Team to…` | Group-owned item |
| No owner | `Someone to…`, `TBD to…` | Unassigned |
| Table column | `Owner` column = `Anita` | First name |

**Ambiguous-owner cases in the corpus** (both people with that first name attended, or there is no attendee list):

| File | Line | Candidates |
|---|---|---|
| `2026-09-17-billing-migration-sync.md` | Priya to sign off the cutover checklist by Monday | Priya Nair, Priya Shah |
| `2026-09-30-q4-offsite.md` | Priya to own the hiring plan for the two QA roles | Priya Nair, Priya Shah (the note itself says "both Priyas … nodded") |
| `2026-09-30-q4-offsite.md` | Rahul to prepare the architecture overview by Friday | Rahul Mehta, Rahul Verma (the note says "it is unclear which Rahul") |
| `2026-10-07-standup.md` | Rahul to review Anita's PR by tomorrow | Rahul Mehta, Rahul Verma |
| `2026-10-08-billing-go-no-go.md` | Priya to circulate the go/no-go summary by EOD | Priya Nair, Priya Shah |
| `2026-09-23-standup.md` | Rahul to rebase the feature branch by Thursday | no attendee list, so roster: Mehta / Verma |
| `untitled.md` | Priya to send the slides by Friday | no attendee list, so roster: Nair / Shah |

Single-owner cases resolve cleanly whenever only one Priya or Rahul attended. For example, in `2026-09-03-billing-migration-sync.md`, Priya means Priya Shah and Rahul means Rahul Verma.

### 3.7 Due dates

| Expression | Example | Notes |
|---|---|---|
| ISO date | `by 2026-09-08` | Exact |
| Day + month name | `by 10 Sep`, `by 2 Oct`, `due 15 October` | No year given |
| Month name + ordinal | `by Oct 3rd`, `by Oct 5th` | No year given |
| Weekday + date | `by Wed 16 Sep`, `for Saturday 10 Oct` | Weekday can be cross-checked |
| Weekday name / abbrev. | `by Friday`, `by Wed`, `by Mon` | Relative to D |
| `next <weekday>` | `by next Tuesday` (said on Mon 2026-10-05) | **Ambiguous**: 10-06 or 10-13 |
| `tomorrow`, `EOD`, `EOD tomorrow` | `by EOD tomorrow`, `…summary tomorrow` (no "by") | Relative to D |
| Period end | `by end of month`, `by end of next week` | **Ambiguous**: Friday or Sunday? |
| Fuzzy period | `by mid-October` | **Approximate** |
| `on <date>` | `demo the portal to Acme on 2026-10-14` | Event date used as due date |
| `due <date>` | `results due 15 October` | Due marker without "by" |
| Event-relative | `before cutover`, `before the next review` | **Unresolvable** |
| Non-due dates | `freeze invoice edits from 9 Oct`, `schedule … for November` | A date is present but it is not a deadline |
| False positives | `cut cloud costs by 10%`, `for the last 6 months` | "by" followed by something that is not a date |
| None | `Sam to share the VPN guide` | Many items have no deadline |

### 3.8 Duplicates across meetings

Tasks are carried forward from meeting to meeting. The wording changes slightly ("the" dropped, "Priya" becomes "Priya N.", an em dash appears), the due date changes, and eventually the task reappears checked. Duplicate groups found:

| Owner, task | Occurrences (meeting date: due as written → resolved) | Expected merged state |
|---|---|---|
| Priya Nair: send (the) revised quote to Acme | 09-01: Friday → 09-04 · 09-08: Friday → 09-11 · 09-15: `[x]` | done |
| Rahul Mehta: set up the staging environment | 09-01: 2026-09-08 · 09-08: `[x]` | done |
| Sam Okafor: confirm cloud budget with finance | 09-01: none · 09-15: Friday → 09-18 · 09-22: `[x]` | done |
| Karan Joshi: export last quarter invoices | 09-03: 10 Sep → 09-10 · 09-17: `[x]` | done |
| Rahul Verma: review the schema mapping doc | 09-03: Monday → 09-07 · 09-17: none | open, due 09-07 |
| Anita Desai: share updated wireframes | 09-15: Thursday → 09-17 · 09-22: Thursday → 09-24 | open, due 09-24 |
| Rahul Mehta: fix the pagination bug | 09-15: none · 09-22: Wednesday → 09-23 | open, due 09-23 |
| Meera Iyer: book the renewal call with Acme's CTO | 09-10: none · 09-28: Wednesday → 09-30 · 10-14: `[x]` | done |
| Anita Desai: finalise the welcome-email copy | 09-14: Wed 16 Sep → 09-16 · 09-24: Friday → 09-25 · 10-05: `[x]` | done |
| Priya Shah: write acceptance tests for the signup flow | 09-14: 18 Sep → 09-18 · 09-24: `[x]` | done |
| Rahul Verma: estimate (the) SSO work | 09-14: none · 09-24: Monday → 09-28 | open, due 09-28 |
| Lena Fischer: collect 5 customer quotes for the landing page | 09-14: end of month → 09-30 · 09-24: 2 Oct → 10-02 | open, due 10-02 |
| Meera Iyer: send Acme the procurement form | 09-22: 2026-09-25 · 10-01: `[x]` | done |
| Karan Joshi: approve the Q4 cloud spend | 09-30: 2026-10-02 · 10-02: `[X]` | done |
| Priya Nair: notify customers about the maintenance window | 09-29: 2026-10-05 · 10-08: `[x]` | done |
| Karan Joshi: freeze invoice edits from 9 Oct | 09-29 · 10-08 (identical) | open, no due date |
| Rahul Mehta: deploy the beta to staging | 10-01: Friday → 10-02 · 10-06: tomorrow → 10-07 · 10-13: `[x]` | done |
| Priya Nair: prepare the renewal one-pager | 09-28: Friday → 10-02 · 10-14: none | open, due 10-02 |
| Karan Joshi: refund affected customers | 09-21 action section (the blockquote copy is excluded) | open, no due date |

**Near-duplicates that must NOT be merged automatically** (different wording, possibly different tasks): "share *first* wireframes" (09-01) vs "share *updated* wireframes"; "fix the top three critical bugs" vs "fix the pagination bug"; "pull Acme's usage report" vs "share the usage report with Meera"; "Someone to update the CRM notes" vs "Lena to update the Acme account notes".

Some items appear **only as completed** (`[x]` with no earlier open occurrence), e.g. "Karan to revoke access for the two ex-contractors" and "Lena to update the Acme account notes". They must be stored as done items.

### 3.9 Information that cannot be reliably extracted

- The owner, for the 7 ambiguous lines in §3.6.
- Any owner in `2026-09-23-standup.md` and `untitled.md` beyond what the roster implies (no attendee list).
- The meeting date of `untitled.md`. That leaves "by Friday" there unresolvable.
- The meeting date of `2026-10-03-sales-pipeline.md` ("sometime last week"). The filename date is a guess.
- Event-relative deadlines: "before cutover", "before the next review".
- Exact meaning of "next Tuesday", "end of next week" and "mid-October".
- Completion signals that exist only in prose ("Revised quote went out", "Customer quotes arrived"). These are deliberately not used.
- Email addresses. No note contains one (see §8.4).

### 3.10 Other formatting quirks

- CRLF line endings: `2026-10-02-finance-sync.md`.
- Non-ASCII characters: em dash `—` in 2 files.
- Very long lines (up to 431 characters) and multi-paragraph discussion: offsite and security review.
- Inline code (`` `variant` ``) in discussion text.
- Free text after the checklist that is not an item: `untitled.md` ("no header, no date, no attendees").

---

## 4. Command-line interface

### 4.1 General

| ID | Requirement |
|---|---|
| FR-CLI-01 | The binary MUST be named `actiontrack` and provide the subcommands `ingest`, `list`, `done`, `followup`, plus `help` / `--help` and `--version`. |
| FR-CLI-02 | Global flags: `--store <path>` (data file location), `--config <path>`, `--today <YYYY-MM-DD>` (override "today" for testing and reproducibility), `--verbose`. `ACTIONTRACK_STORE`, `ACTIONTRACK_CONFIG` and `ACTIONTRACK_TODAY` env vars MUST be honoured. Flags take precedence over env vars. |
| FR-CLI-03 | A missing subcommand, unknown subcommand, unknown flag, missing required argument, extra positional argument or invalid flag value MUST print a one-line error plus usage for that subcommand to **stderr** and exit with code **2**. |
| FR-CLI-04 | Normal output goes to stdout. Warnings and errors go to stderr. |
| FR-CLI-05 | `list` and `followup` MUST support `--json` for machine-readable output. `ingest` SHOULD support it. |
| FR-CLI-06 | Exit codes: `0` success (warnings allowed) · `1` runtime failure (I/O, corrupt store, persistence error) · `2` usage / validation error · `3` not found (unknown ID, unknown owner) · `4` ambiguous input (e.g. owner name matches several people). |
| FR-CLI-07 | Error messages MUST name the offending input and suggest a fix where possible (e.g. "Owner 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name."). |

### 4.2 `actiontrack ingest <folder>`

| ID | Requirement |
|---|---|
| FR-ING-01 | MUST read every regular file in `<folder>` (non-recursive) whose extension is `.md`, case-insensitive. Other files (e.g. `.txt`) MUST be ignored. With `--verbose` they SHOULD be listed as ignored. |
| FR-ING-02 | `<folder>` missing, not a directory or not readable is a usage error: exit 2 with a clear message. An empty folder or one with no `.md` files is not an error: report "0 files" and exit 0. |
| FR-ING-03 | Files MUST be processed in a deterministic order (lexicographic by filename). |
| FR-ING-04 | Each file MUST be processed independently. A failure in one file (unreadable, binary, invalid UTF-8, too large, parse failure) MUST be recorded as **skipped with a reason** and MUST NOT stop processing of other files (G5). |
| FR-ING-05 | A file is **skipped** (not ingested) when it is: empty or whitespace-only; not valid UTF-8 or contains NUL bytes (binary); larger than the configured limit (default 5 MB); or unreadable (permissions, I/O error). |
| FR-ING-06 | A file with missing or unparseable metadata (no title, date or attendees) is **not** skipped. Its action items MUST still be ingested with the relevant flags and a warning (decision D-7). |
| FR-ING-07 | A file with valid structure but zero action items MUST be reported as "0 items" and is not an error. |
| FR-ING-08 | Extraction MUST follow §5 (metadata and action items), §6 (owners) and §7 (dates and duplicates). |
| FR-ING-09 | Ingest MUST be **idempotent**: ingesting the same folder twice without changes MUST NOT create new items or change any item. |
| FR-ING-10 | Re-ingesting a **changed** file MUST replace that file's previous occurrences with the new ones, then re-merge. Items whose only occurrences came from that file and no longer appear MUST be marked `orphaned` (kept, not deleted) and reported. |
| FR-ING-11 | All changes from one ingest run MUST be persisted **atomically**: either the whole run is saved or nothing is (§9). |
| FR-ING-12 | At the end, ingest MUST print a report: per file, its status (`ingested` / `skipped` / `ignored`), number of items found, and warnings. Then a summary: files scanned, ingested, skipped; items new, updated, unchanged, merged; and counts of flagged items (ambiguous owner, unassigned, inferred or unresolved date). |
| FR-ING-13 | Ingest MUST exit 0 if the run completed, even when some files were skipped. `--strict` MAY make skipped files produce exit code 1. |

### 4.3 `actiontrack list`

| ID | Requirement |
|---|---|
| FR-LST-01 | Without filters, MUST display all stored items except `orphaned` ones (shown with `--all`). |
| FR-LST-02 | Columns: `ID`, `Status`, `Owner`, `Task`, `Due`, `Source` (latest meeting date + file name) and `Flags`. Flags use short markers, e.g. `owner?` ambiguous owner, `date~` inferred/approximate date, `date?` unresolved date. |
| FR-LST-03 | Default sort: overdue first, then by due date ascending, then items with no due date, then by ID. |
| FR-LST-04 | `--owner <name>`: case-insensitive. Matches a full name (`"Priya Nair"`), a first name (`Priya` matches all Priyas, **including items ambiguous between them**), first name + initial (`"Priya N."`), or the special values `unassigned`, `group` / `everyone` / `team`. An owner matching nobody returns an empty list with exit 0 and a note on stderr. |
| FR-LST-05 | `--status open\|done\|overdue`. The displayed statuses are **mutually exclusive** (§7.4): `open` = not done and not overdue, `overdue` = not done and past due, `done` = completed. Any other value is a usage error (exit 2). |
| FR-LST-06 | `--due-before <date>`: accepts `YYYY-MM-DD` (plus `today` / `tomorrow`). Returns items whose due date is **strictly before** the given date. Items with no due date are excluded. An invalid or impossible date (e.g. `2026-02-30`, `next week`) is a usage error (exit 2). |
| FR-LST-07 | Filters combine with logical AND. |
| FR-LST-08 | Empty results print "No action items match." and exit 0. |
| FR-LST-09 | `--json` outputs an array of item objects with all fields, including occurrences and flags. |
| FR-LST-10 | Long task text MUST be truncated in table mode to fit the terminal (or 80 columns when not a TTY). The full text is shown with `--wide` or `--json`. |

### 4.4 `actiontrack done <id>`

| ID | Requirement |
|---|---|
| FR-DON-01 | Marks the item with the given ID as done, records `completed_at` (Today) and `completed_by = cli`, and persists atomically. |
| FR-DON-02 | A non-numeric or missing ID is a usage error (exit 2). An unknown ID exits 3 ("No action item with ID 42."). |
| FR-DON-03 | Marking an already-done item is idempotent: print "already done" and exit 0. |
| FR-DON-04 | A manual `done` is **sticky**: a later ingest that sees an unchecked `[ ]` occurrence MUST NOT reopen the item. It SHOULD print a warning. |
| FR-DON-05 | `done` SHOULD accept multiple IDs (`done 3 7 9`) and report each result. |
| FR-DON-06 | `actiontrack reopen <id>` MAY be provided to undo a mistaken `done`. |

### 4.5 `actiontrack followup <owner>`

| ID | Requirement |
|---|---|
| FR-FUP-01 | `<owner>` MUST resolve to **exactly one person** (§6). An ambiguous name (`Priya`) exits 4 and lists the candidates. An unknown name exits 3. Group / unassigned values are rejected (exit 2). |
| FR-FUP-02 | The email MUST include every item owned or co-owned by that person whose status is **overdue** or **open**, grouped in that order and sorted by due date. Done and orphaned items are excluded. |
| FR-FUP-03 | Items whose owner is *ambiguous* and whose candidates include this person MUST NOT be included by default. The CLI MUST list them on stderr ("3 items may also belong to Priya Nair, see IDs …"). `--include-ambiguous` adds them in a separate, clearly labelled section ("Please confirm whether these are yours"). |
| FR-FUP-04 | If there are no open or overdue items, the CLI prints "No open items for <name>; no draft created." and exits 0. No draft payload is produced. |
| FR-FUP-05 | Each listed item shows: task, due date (or "no due date"), days overdue when overdue, source meeting title and date, and the item ID. Inferred dates are marked "(approx.)". |
| FR-FUP-06 | The email MUST NOT include meeting discussion text. It contains only the owner's action-item lines (confidentiality: e.g. the security review states its findings must not be shared outside the group). |
| FR-FUP-07 | Output is a **draft payload** (§8) printed for review and, with `--json`, emitted as `{to, subject, body, item_ids, warnings}` for an MCP-capable agent to turn into a Gmail draft. `--out <file>` writes the payload to a file. |
| FR-FUP-08 | The CLI MUST NOT contain any code path that sends email (G6). |

---

## 5. Extraction rules: metadata and action items

### 5.1 Pre-processing
| ID | Requirement |
|---|---|
| FR-EXT-01 | Normalise line endings (CRLF / CR to LF) and strip a UTF-8 BOM before parsing. |
| FR-EXT-02 | Recognise YAML front matter only when `---` is the very first line and a closing `---` exists. Front matter that fails to parse produces a warning and falls back to heading-style parsing. It does not cause a skip. |

### 5.2 Meeting metadata
| ID | Requirement |
|---|---|
| FR-EXT-10 | **Title**: front matter `title`, else the first `# Meeting: <title>` heading, else the first `#` heading, else the filename stem. |
| FR-EXT-11 | **Date**: front matter `date`, else a `Date:` line (case-insensitive) near the top of the file. Accepted formats MUST include `YYYY-MM-DD`, `D Month YYYY`, `Weekday, D Month YYYY`, `Month D, YYYY`, with full or abbreviated month and weekday names. If both a weekday and a date are given and they disagree, use the date and add a warning. |
| FR-EXT-12 | **Date fallback**: if the date is missing or unparseable, use a `YYYY-MM-DD` prefix in the filename and set flag `meeting_date_inferred`, with a warning. If that also fails, the meeting date is **unknown** (flag `meeting_date_unknown`). |
| FR-EXT-13 | If the header date and the filename date disagree, the header wins and a warning is emitted. |
| FR-EXT-14 | **Attendees**: front matter `attendees` (YAML list or comma string), else an `Attendees:` line, split on commas and trimmed. Missing attendees produce an empty list plus a warning. |
| FR-EXT-15 | All names seen in any attendee list across the store form the **roster** used in §6. |

### 5.3 Action-item detection
| ID | Requirement |
|---|---|
| FR-EXT-20 | An occurrence is any of: (a) a Markdown task-list line: optional indentation, bullet `-`, `*` or `+`, then `[ ]`, `[x]` or `[X]`, then text; (b) a line starting with `ACTION:` (case-insensitive), treated as open; (c) a row of a Markdown table whose header contains an *Owner* column and an *Action* or *Task* column (optional *Due* and *Status* columns). |
| FR-EXT-21 | Occurrences are detected **anywhere** in the document, not only under an "Action items" heading. |
| FR-EXT-22 | Nested task lines are independent occurrences. The parent's item ID MAY be recorded. |
| FR-EXT-23 | MUST exclude content inside fenced code blocks (```` ``` ```` / `~~~`), HTML comments (single- or multi-line), blockquotes (`>`), and YAML front matter. |
| FR-EXT-24 | `[x]` / `[X]` means done, `[ ]` means open. |
| FR-EXT-25 | Each occurrence stores: source file path, line number, raw line text, meeting title, meeting date (and its flags), checkbox state, parsed owner text, description and due-date text. |
| FR-EXT-26 | A checklist line whose text cannot be split into owner and task (no "`<name> to`" pattern) is still ingested as **unassigned**, with the whole text as the description. |

### 5.4 Splitting owner, task and due date
| ID | Requirement |
|---|---|
| FR-EXT-30 | Owner patterns (in order): `@handle:` · `<Names> (with <Names>) to` · `<Name> & <Name> to` / `<Name> and <Name> to` · `<Name> [Initial.] to`. Owner text is everything before the first ` to ` that matches a name, group or unassigned keyword. |
| FR-EXT-31 | Due-date phrase: the **last** due marker in the text (`by`, `due`, `due by`, `on`, `before`, `deadline`) followed by a recognised date expression (§7.1). Also a bare trailing `tomorrow` / `today` / `EOD` / `EOD tomorrow`. A marker followed by something that is not a date (`by 10%`) is ignored and scanning continues. |
| FR-EXT-32 | `from <date>` and `for <date or month>` are **not** due markers. The text stays in the description and the item gets no due date from it. |
| FR-EXT-33 | Description = text after the owner's ` to `, with the due phrase removed, trailing punctuation and dangling separators (`—`, `-`, `,`) trimmed. The raw line is always retained. |

---

## 6. Owner resolution

| ID | Requirement |
|---|---|
| FR-OWN-01 | Each item's owner is one of: **person(s)** (one or more resolved full names), **ambiguous** (a list of candidate full names), **group** (`everyone`, `team`, `all`), or **unassigned** (`someone`, `TBD`, `owner`, `nobody`, or no owner pattern). |
| FR-OWN-02 | Resolution order for a name token: (1) exact full name; (2) first name + surname initial (`Priya N.`); (3) first name, against **this meeting's attendees**; (4) if no attendee list exists, or the name isn't among the attendees, against the **roster**. |
| FR-OWN-03 | A unique match resolves the owner. A match from step 4 adds flag `owner_inferred_from_roster`. |
| FR-OWN-04 | More than one match makes the owner **ambiguous**, with the candidate list stored and flag `owner_ambiguous`. The tool MUST NOT pick one. |
| FR-OWN-05 | No match: store the name as written (e.g. `Alex`), flag `owner_unknown`, and still list it under `--owner Alex`. It cannot be used for `followup` until it resolves to a full name. |
| FR-OWN-06 | Matching is case-insensitive and ignores surrounding whitespace and punctuation. |
| FR-OWN-07 | Collaborators (`(with X)`) are resolved the same way and stored separately. They are shown in `list`, but the item is not included in the collaborator's follow-up. |
| FR-OWN-08 | `actiontrack assign <id> <full name>` SHOULD exist so a user can resolve ambiguous or unassigned owners. A manual assignment is sticky across re-ingests, like `done`. |

Group items are stored once with owner type `group` (decision D-6). They appear under `list --owner everyone` and are excluded from individual follow-ups.

---

## 7. Dates, duplicates and status

### 7.1 Due-date resolution (meeting date = D)

| Expression | Resolution | Flag |
|---|---|---|
| `YYYY-MM-DD` | Exact. An impossible date (`2026-02-30`) gives no due date. | `date_invalid` |
| `D Mon`, `D Month`, `Mon D`, `Mon Dth` | Year of D. If that date is more than 60 days **before** D, use year + 1 (handles the Dec→Jan rollover). | (none) |
| `Weekday D Mon` | As above. If the weekday disagrees with the date, keep the date and flag. | `date_conflict` |
| `<weekday>` / abbreviation (`Fri`, `Wed`) | Next occurrence **strictly after** D (said on a Friday, "by Friday" means D + 7). | (none) |
| `next <weekday>` | That weekday in the **following calendar week** (weeks start Monday). Example: Mon 2026-10-05, "next Tuesday" gives 2026-10-13. | `date_ambiguous` |
| `today`, `EOD`, `end of day` | D | (none) |
| `tomorrow`, `EOD tomorrow` | D + 1 | (none) |
| `end of (this) week` | Friday of D's week (or D itself if D is later in the week) | `date_ambiguous` |
| `end of next week` | Friday of the following week | `date_ambiguous` |
| `end of (the) month` | Last day of D's month | (none) |
| `mid-<Month>` | 15th of that month | `date_approximate` |
| `end of <Month>` | Last day of that month | (none) |
| Event-relative (`before cutover`, `before the next review`) | No due date, raw text kept | `date_unresolved` |
| Any relative expression when D is unknown | No due date, raw text kept | `date_unresolved` |
| Any relative expression when D was inferred from the filename | Resolved against the inferred D | `date_inferred` |

| ID | Requirement |
|---|---|
| FR-DAT-01 | The resolution rules above MUST be implemented and unit-tested, including every expression found in §3.7. |
| FR-DAT-02 | The original due-date text MUST always be stored next to the resolved date. |
| FR-DAT-03 | Flagged dates MUST be visible in `list` (flag column) and in follow-up emails ("approx."). |
| FR-DAT-04 | Items with no due date are never overdue. |

### 7.2 Duplicate detection and merging (decision D-3)

| ID | Requirement |
|---|---|
| FR-DUP-01 | **Duplicate key** = resolved owner identity + normalised description. Owner identity is the sorted full names, the sorted candidate set for ambiguous owners, or the literal `group` / `unassigned`. Normalised description: lower-case; strip leading owner text and the due phrase; remove articles (`a`, `an`, `the`); replace punctuation and dashes with spaces; collapse whitespace. |
| FR-DUP-02 | Occurrences with the same key, across files or within one file, MUST merge into a single action item that keeps **all** occurrences. |
| FR-DUP-03 | The merged **due date** comes from the most recent occurrence (by meeting date) that states a resolvable due date. Earlier due dates stay in the history. |
| FR-DUP-04 | The merged **checkbox status** is that of the most recent occurrence by meeting date. Occurrences with an unknown meeting date never override dated ones. Ties on the same date are broken by filename order. A manual `done` or `assign` always wins (FR-DON-04, FR-OWN-08). |
| FR-DUP-05 | No fuzzy matching in v1. Near-duplicates (§3.8) stay separate. A `--suggest-duplicates` report MAY be added later. |
| FR-DUP-06 | Merging MUST be deterministic and independent of ingest order. Ingesting files one by one or all at once gives the same result. |

### 7.3 Item IDs
| ID | Requirement |
|---|---|
| FR-ID-01 | Each action item gets a short positive integer ID on creation. IDs are never reused and stay stable across re-ingests, because the duplicate key maps back to the existing item. |

### 7.4 Status model
| Stored state | Displayed status |
|---|---|
| done (from `[x]` or `actiontrack done`) | `done` |
| not done, due date < Today | `overdue` |
| not done, due date ≥ Today or no due date | `open` |

Overdue is **derived at query time** from Today (or `--today`), never stored. An item due *today* is open, not overdue.

---

## 8. Follow-up email drafts

### 8.1 Architecture (decision D-1)
The CLI **renders** the email. An MCP-capable agent (e.g. Claude Code with the Gmail connector) **creates the Gmail draft** from the CLI's JSON output by calling the Gmail `create_draft` tool.

```
actiontrack followup "Rahul Mehta" --json
        │  {to, subject, body, item_ids}
        ▼
Claude Code / MCP client ──► Gmail MCP: create_draft   (never send_message)
        ▼
Human reviews the draft in Gmail and sends it manually
```

| ID | Requirement |
|---|---|
| FR-EML-01 | The CLI MUST have no network or email-sending capability. It is fully testable offline. |
| FR-EML-02 | The repository MUST include agent instructions (e.g. a `CLAUDE.md` section or a skill) stating that follow-ups are created **only** with Gmail `create_draft` and that no send, reply or forward tool may be used. |
| FR-EML-03 | After the draft is created, the agent SHOULD report the draft ID/link back to the user. Recording the draft in the store (`followup --record-draft <draft-id>`) MAY be supported to avoid duplicate drafts. |

### 8.2 Recipient address (decision D-2)
| ID | Requirement |
|---|---|
| FR-EML-10 | The address is derived from the owner's full name with a configurable template, default `{first}.{last}@{domain}`, lower-cased, diacritics removed, spaces and apostrophes removed. |
| FR-EML-11 | `domain` MUST be set in config. If it is missing, `followup` exits 2 with "email domain not configured". |
| FR-EML-12 | An optional per-person override map (`"Priya Nair": "pnair@…"`) takes precedence over the template. |
| FR-EML-13 | If the owner has no known surname (e.g. `owner_unknown`), no address can be derived and `followup` fails with exit 3 and a clear message. |

### 8.3 Content
| ID | Requirement |
|---|---|
| FR-EML-20 | Subject: `Follow-up: your open action items (<n> overdue)`. When none are overdue: `Follow-up: your open action items`. |
| FR-EML-21 | Plain-text body: greeting with first name; an **Overdue** section, then an **Open** section; each line as in FR-FUP-05; a closing asking for status updates. The template SHOULD be configurable. |
| FR-EML-22 | Output MUST be deterministic for the same store and Today. |

### 8.4 Example (Today = 2026-10-15, owner Rahul Mehta)
```
To: rahul.mehta@<domain>
Subject: Follow-up: your open action items (4 overdue)

Hi Rahul,

Here is a summary of your action items from recent meetings.

Overdue
  • #5  Open the repo access request: due 2026-09-03 (42 days overdue), Team standup, 2026-09-02
  • #14 Finish login screen: due 2026-09-09 (36 days overdue), Quote portal weekly, 2026-09-08
  • #31 Agree on the component API (with Anita Desai): due 2026-09-23 (22 days overdue), Design review (brain dump), 2026-09-18
  • #20 Fix the pagination bug: due 2026-09-23 (22 days overdue), Quote portal weekly, 2026-09-22

Could you reply with a quick status update on each?

Thanks
```

On stderr, not in the email (FR-FUP-03): `warning: 3 items say "Rahul" and may belong to Rahul Mehta or Rahul Verma (09-23 rebase, 09-30 architecture overview, 10-07 PR review). Use --include-ambiguous or 'actiontrack assign'.`

Item IDs in this example are illustrative.

---

## 9. Persistence

| ID | Requirement |
|---|---|
| NFR-STO-01 | Data is stored locally in a single file, default `$XDG_DATA_HOME/actiontrack/store.json` (falling back to `~/.local/share/actiontrack/store.json`; the OS equivalent on macOS/Windows). It can be overridden by `--store` / `ACTIONTRACK_STORE`. The storage engine (JSON vs. embedded DB) is decided at design time. JSON is preferred for transparency. |
| NFR-STO-02 | The store MUST carry a `schema_version`. Opening a newer, unknown version MUST fail safely (exit 1) without modifying the file. |
| NFR-STO-03 | Writes MUST be atomic: write to a temporary file in the same directory, fsync, then rename. A crash or error never leaves a half-written store. |
| NFR-STO-04 | A missing store means an empty store, and the store directory is created on first write. |
| NFR-STO-05 | A corrupt or unreadable store MUST produce exit 1 with the path and the parse error. The tool MUST NOT overwrite it. It SHOULD suggest restoring from the `.bak` copy kept from the previous successful write. |
| NFR-STO-06 | Concurrent invocations MUST NOT corrupt the store. Use an advisory lock file; a second writer waits briefly, then fails with a clear message. |
| NFR-STO-07 | Persisted per item: ID, duplicate key, owner (type, names, candidates, collaborators), description, due date + raw text + flags, stored status, completion source and timestamp, manual overrides, all occurrences (§5.3 FR-EXT-25), and created/updated timestamps. |

---

## 10. Non-functional requirements

| ID | Requirement |
|---|---|
| NFR-01 | **Language and packaging:** Go (current stable, ≥ 1.22), a single statically linked binary with no cgo, built for Linux, macOS and Windows. |
| NFR-02 | **Dependencies:** standard library preferred. A small, well-maintained CLI library (e.g. cobra) and a YAML parser are acceptable. No network access at runtime. |
| NFR-03 | **Performance:** ingest 1,000 notes of up to 100 KB each in under 5 s on a developer laptop. `list` over 10,000 items in under 1 s. |
| NFR-04 | **Determinism:** identical inputs, store and Today MUST produce identical output (ordering, IDs, email text). |
| NFR-05 | **Robustness:** no panic may escape to the user. Unexpected per-file errors are caught, reported and the file skipped. |
| NFR-06 | **Testability:** the `notes/` corpus is used as a golden-file fixture. Every expectation in §11 is an automated test. Date logic is tested with a fixed Today. Parser, resolver, merger, store and CLI layers are separately unit-testable. |
| NFR-07 | **Privacy:** notes and the store stay on the local machine. Follow-ups contain only the owner's own action-item lines (FR-FUP-06). |
| NFR-08 | **Usability:** `--help` for every command with examples. Messages say what happened and what to do next. |
| NFR-09 | **Logging:** `--verbose` prints per-line parse decisions (why a line was or wasn't an action item, how an owner and date were resolved) to stderr. |

---

## 11. Acceptance criteria (against the `notes/` corpus)

Run `actiontrack ingest notes/` with `--today 2026-10-15` and an empty store.

### 11.1 File handling
- AC-01: 35 `.md` files are scanned. `2026-09-19-offsite-draft.txt` is ignored, and "Book the venue" is not ingested.
- AC-02: `scratch.md` is skipped with reason "binary / invalid UTF-8". `2026-09-09-notes-final-v2.md` is skipped with reason "empty file". The run continues and exits 0.
- AC-03: `untitled.md` is ingested with warnings (no title, no date, no attendees). It yields 2 items, and "no header, no date, no attendees" is not an item.
- AC-04: `2026-10-02-finance-sync.md` (CRLF) parses identically to an LF version.
- AC-05: Running ingest a second time reports 0 new and 0 updated items.

### 11.2 Metadata
- AC-10: `2026-09-09-qa-standup.md` meeting date = 2026-09-09. `2026-09-14-onboarding-flow-design.md` = 2026-09-14.
- AC-11: `2026-09-16-standup.md` (front matter) has title "Team standup", date 2026-09-16 and 3 attendees.
- AC-12: `2026-10-03-sales-pipeline.md` has meeting date 2026-10-03 with flag `meeting_date_inferred` and a warning.
- AC-13: `2026-09-23-standup.md` gives a warning "no attendees". "Sam" resolves to Sam Okafor (`owner_inferred_from_roster`). "Rahul" is ambiguous {Rahul Mehta, Rahul Verma}.

### 11.3 Detection and exclusion
- AC-20: `2026-09-21-incident-review.md` yields exactly 4 items. The blockquoted refund line is excluded, and "Karan to refund affected customers" has no due date.
- AC-21: `2026-10-09-security-review.md` yields exactly 4 items. The code-block and HTML-comment lines are excluded.
- AC-22: `2026-09-30-q4-offsite.md` yields 9 items, including the nested Karan item (due 2026-10-05), the `*` and `+` bullet items, the table row (Anita Desai, "Refresh the brand kit", due 2026-10-09) and the `ACTION:` line (Karan Joshi, due 2026-10-01).
- AC-23: `[X]` in `2026-10-02-finance-sync.md` is treated as done.

### 11.4 Owners
- AC-30: `2026-09-03`: "Priya" means Priya Shah and "Rahul" means Rahul Verma. `2026-09-01`: "Priya" means Priya Nair and "Rahul" means Rahul Mehta.
- AC-31: `Priya N.` resolves to Priya Nair and `Priya S.` to Priya Shah.
- AC-32: The 7 lines in §3.6 are `owner_ambiguous` with the listed candidates.
- AC-33: `@anita:` resolves to Anita Desai. "Anita & Rahul" (09-18) is co-owned by Anita Desai and Rahul Mehta. "Lena (with Priya)" has owner Lena Fischer and collaborator Priya Nair.
- AC-34: "Someone…" and "TBD…" are `unassigned`. "Everyone…" and "Team…" are `group`.

### 11.5 Dates
- AC-40: 09-01 "by Friday" gives 2026-09-04. 09-08 "— by Friday" gives 2026-09-11. 10-10 (Sat) "by Tuesday" gives 2026-10-13.
- AC-41: 09-21 "by EOD tomorrow" gives 2026-09-22. 10-08 "by EOD" gives 2026-10-08. 09-30 offsite "…summary tomorrow" gives 2026-10-01.
- AC-42: "by 10 Sep" gives 2026-09-10. "by Oct 3rd" gives 2026-10-03. "due 15 October" gives 2026-10-15. "by Wed 16 Sep" gives 2026-09-16.
- AC-43: 09-14 "by end of month" gives 2026-09-30. 09-03 "by end of next week" gives 2026-09-11 (`date_ambiguous`).
- AC-44: 10-05 "by next Tuesday" gives 2026-10-13 (`date_ambiguous`). "by mid-October" gives 2026-10-15 (`date_approximate`).
- AC-45: "cut cloud costs by 10% — proposal by 2026-10-09" gives due 2026-10-09. "10%" is not treated as a date.
- AC-46: "before cutover", "before the next review", and `untitled.md` "by Friday" give no due date (`date_unresolved`).
- AC-47: "freeze invoice edits from 9 Oct", "schedule cutover for Saturday 10 Oct" and "schedule the QBR for November" have no due date.
- AC-48: "demo the portal to Acme on 2026-10-14" gives 2026-10-14.

### 11.6 Duplicates and status
- AC-50: Each row in the §3.8 duplicate table becomes exactly one item with the listed merged state and due date.
- AC-51: The §3.8 near-duplicates remain separate items.
- AC-52: "Karan to revoke access for the two ex-contractors" is stored as done.
- AC-53: `done <id>` on "Rahul Verma: review the schema mapping doc" persists. Re-ingesting does not reopen it.

### 11.7 Commands
- AC-60: `list --status overdue` with Today 2026-10-15 includes "Rahul Mehta: fix the pagination bug" (due 2026-09-23). It excludes all done items and items with no due date.
- AC-61: `list --owner Priya` returns items of both Priyas plus ambiguous Priya items. `list --owner "Priya Shah"` excludes items ambiguous between the Priyas.
- AC-62: `list --due-before 2026-13-01` exits 2. `list --status pending` exits 2.
- AC-63: `done abc` exits 2. `done 99999` exits 3.
- AC-64: `followup Priya` exits 4 listing both Priyas. `followup "Rahul Mehta"` emits a payload to `rahul.mehta@<domain>` listing overdue items first and never including done items.
- AC-65: `followup Bob` exits 3. `followup` with no argument exits 2.
- AC-66: A store write failure (e.g. read-only directory) during ingest exits 1 and leaves the previous store unchanged.

---

## 12. Decisions log

| ID | Decision | Source |
|---|---|---|
| D-1 | The CLI renders the follow-up. An MCP agent creates the Gmail draft via `create_draft`. The CLI never sends. | Stakeholder, 2026-12-01 |
| D-2 | Recipient emails are derived from a configurable pattern, default `{first}.{last}@{domain}`, with the domain in config and optional overrides. | Stakeholder, 2026-12-01 |
| D-3 | Duplicates are merged into one item keeping all sources. The latest meeting's stated due date wins. The latest checkbox state wins. | Stakeholder, 2026-12-01 |
| D-4 | Ambiguous dates get a documented default **and** a visible flag. | Stakeholder, 2026-12-01 |
| D-5 | Implementation in Go. | Stakeholder, 2026-12-01 |
| D-6 | Group owners ("Everyone", "Team") are stored as one item with owner type `group` and excluded from individual follow-ups. | Stakeholder, 2026-12-01 |
| D-7 | Files with missing metadata but parseable action items are ingested with flags rather than skipped, so items aren't lost (G1). Only empty, binary, unreadable or oversized files are skipped. | Analyst default, can be revised |
| D-8 | Ambiguous owners are never guessed. They are stored with candidates and resolved manually via `assign`. | Analyst default, can be revised |
| D-9 | `open`, `overdue` and `done` are mutually exclusive displayed statuses. Overdue is derived, not stored. | Analyst default, can be revised |
| D-10 | `from <date>` / `for <date>` are not treated as due dates. | Analyst default, can be revised |
| D-11 | When the header date is unusable, the filename date is used as the meeting date, with a flag. | Analyst default, can be revised |

## 13. Open questions (non-blocking)

| ID | Question | Current default |
|---|---|---|
| Q-1 | Should "by Friday" said *on* a Friday mean the same day or a week later? | One week later (strictly after D) |
| Q-2 | Should `followup` for a person also include their **collaborator** items ("Lena (with Priya)")? | No |
| Q-3 | Should a later unchecked `[ ]` reopen an item that an earlier note marked `[x]`? | Yes, the latest occurrence wins, unless it was marked done via the CLI |
| Q-4 | What should happen to items whose source file is deleted from the folder? | Kept as-is. Only changed files cause `orphaned` |
| Q-5 | Should `ingest` recurse into subfolders (`--recursive`)? | No in v1 |
| Q-6 | Should the agent instructions also create one draft per owner for *all* owners (`followup --all`)? | Not in v1 |
