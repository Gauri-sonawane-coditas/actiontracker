# ingest: Specification

| | |
|---|---|
| **Module** | `ingest` (feature: `actiontrack ingest <folder>`) |
| **Status** | Draft for review |
| **Source** | [requirement.md](../../requirement.md) v1.0 (approved) |
| **Depends on** | [core](../core/spec.md) only |
| **Related** | [plan.md](plan.md) · [testcases.md](testcases.md) · [specs/README.md](../README.md) |

## 1. Purpose

`ingest` turns a folder of Markdown meeting notes into tracked action items. It scans the folder, parses each note, resolves relative due dates and owners, merges duplicates, and saves the result atomically. It reports, per file, what happened.

This module also contains the Markdown parsing, date resolution and duplicate-merging logic, because only `ingest` uses them (the other features read the store).

### 1.1 In scope
Folder scan and file gate · Markdown parsing (metadata, action-item detection, owner/task/due splitting) · relative-date resolution · owner resolution · duplicate key and merge · item IDs for new items · re-ingest, orphaning and idempotency · sticky overrides on re-ingest · ingest report (text and JSON) · verbose trace.

### 1.2 Out of scope
Store format, locking, roster storage, name matching primitives, CLI date arguments, exit-code mapping (all `core`) · listing (`list`) · marking done / assigning (`done`) · email (`followup`).

### 1.3 Terms
**D** = the meeting date of a note. **Occurrence** and **item** are as defined in the requirements glossary and in core SP-CORE-01/02. **D-dependent expression** = any date expression other than a complete `YYYY-MM-DD` date.

---

## 2. Command

### SP-ING-01 Syntax
```
actiontrack ingest <folder> [--json]
```
Plus the global flags (core SP-CORE-20). Exactly one positional argument. `--json` prints the report as one JSON document (core SP-CORE-25). `--strict` is **deferred** (SP-ING-35).

### SP-ING-02 Folder validation (FR-ING-02)
| Condition | Result |
|---|---|
| `<folder>` missing, not a directory, or not readable | Usage error, exit 2: `error: cannot read folder '<path>': <reason>` |
| Folder exists but has no `.md` files (or is empty) | Not an error. Report `0 files scanned`; exit 0. Store untouched |

---

## 3. Scanning and file gate

### SP-ING-03 Discovery (FR-ING-01, FR-ING-03)
- Non-recursive: only direct children of `<folder>`. Subdirectories are ignored.
- A file is a **candidate** when it is a regular file (symbolic links to regular files are followed, CL-13) and its extension is `.md`, compared case-insensitively (`.MD` counts).
- Every other directory entry is **ignored**. In `--verbose` mode each ignored entry is listed with the reason `not a .md file` or `not a regular file`.
- Candidates are processed in **lexicographic order by file name** (byte order), regardless of OS enumeration order (core SP-CORE-30).
- The canonical path stored for a file is its absolute, cleaned path.

### SP-ING-04 File gate (FR-ING-04, FR-ING-05)
Each candidate passes these checks **in order**. The first failure marks the file **skipped** with the given reason; the file contributes nothing to the store.

| # | Check | Skip reason (exact text) |
|---|---|---|
| 1 | Size (from file info) is greater than `ingest.max_file_bytes` (default 5 MB, core SP-CORE-19) | `file too large (<bytes> bytes > limit <limit>)` |
| 2 | File cannot be opened or read (permissions, I/O error) | `unreadable: <os error>` |
| 3 | Content is empty or contains only whitespace | `empty file` |
| 4 | Content contains a NUL byte, or is not valid UTF-8 | `binary or invalid UTF-8` |

A UTF-8 byte-order mark is allowed (it is removed in SP-ING-07).

### SP-ING-05 Failure isolation (FR-ING-04, NFR-05)
- A candidate is processed independently. Any failure in one file, including a recovered panic inside parsing, marks that file **skipped** with reason `internal error: <message>` and processing continues with the next file.
- A skipped file is **never** an error exit by itself (FR-ING-13).
- Parsing never aborts the run; at worst a file is skipped.

---

## 4. Run pipeline

### SP-ING-06 Phases and atomicity (FR-ING-11, FR-ING-12)
1. **Acquire** the store lock, then **load** the store (core SP-CORE-14, SP-CORE-17).
2. **Scan** (SP-ING-03, 04), then **parse** every candidate that passed the gate (SP-ING-07..23), in file-name order, producing a note record and occurrences per file.
3. **Stage** the results in memory: for each parsed file, replace its previous note record and occurrences (SP-ING-30).
4. **Rebuild** all items from all occurrences in the staged store: resolve owners (SP-ING-25), group by key (SP-ING-26), derive item fields (SP-ING-27), assign IDs to new items (SP-ING-29), apply orphaning (SP-ING-30), apply overrides (SP-ING-31).
5. **Save** once, atomically (core SP-CORE-15), but only if the staged store differs from the loaded one (SP-ING-30, idempotency).
6. **Report** (SP-ING-32).

If step 5 fails the run exits 1 and the store keeps its previous content (AC-66). Nothing from this run is partially saved. A report is not printed as if the run had succeeded; the error message names the persistence failure.

---

## 5. Parsing a note

Parsing one file yields a **note record** (core SP-CORE-02a), a list of **occurrences** (core SP-CORE-02) and a list of **warnings**. Every warning is attached to the file and shown in the report.

### SP-ING-07 Pre-processing (FR-EXT-01)
1. Remove a leading UTF-8 BOM.
2. Convert `\r\n` and lone `\r` to `\n`.
3. Split into lines. Line numbers are 1-based and refer to these lines.

### SP-ING-08 Front matter (FR-EXT-02)
- Front matter exists only if line 1 is exactly `---` (trailing spaces allowed) **and** a later line is exactly `---`. The region between them is parsed as YAML.
- Recognised keys (case-insensitive): `title` (string), `date` (string or YAML date), `attendees` (list of strings, or a comma-separated string).
- The whole region, including both delimiters, is excluded from action-item detection (SP-ING-14).
- If the YAML is malformed: add warning `front matter is not valid YAML; using heading-style parsing`; ignore the front matter's values; **do not skip the file** (FR-EXT-02).
- If line 1 is `---` but there is no closing `---`, there is no front matter and the line is ordinary text.

### SP-ING-09 Title (FR-EXT-10)
First available: front-matter `title`; first line matching `# Meeting: <title>` (case-insensitive prefix, single `#`); first line starting with a single `# `; the file name without extension. If the title came from the file name, add warning `no title found; using file name`.

### SP-ING-10 Meeting date (FR-EXT-11, CL-05)
Source, in order: front-matter `date`; the first line within the first **20 lines of the file** (after any front matter) that matches `Date:` (case-insensitive, optional leading `#` or `**`, colon required) and whose value parses.

Accepted value formats (month and weekday names are case-insensitive, full or abbreviated; `Sept` is accepted):

| Format | Example |
|---|---|
| `YYYY-MM-DD` | `2026-09-01` |
| `D Month YYYY` | `9 September 2026` |
| `Weekday, D Month YYYY` (comma optional) | `Monday, 14 September 2026` |
| `Month D, YYYY` | `September 9, 2026` |

An impossible calendar date (e.g. `2026-02-30`) does not parse. If a weekday is present and disagrees with the date, the date is used and warning `weekday '<given>' does not match <date>` is added.

### SP-ING-11 Meeting-date fallback (FR-EXT-12, FR-EXT-13, D-11)
| Situation | Meeting date | Flags | Warning |
|---|---|---|---|
| A header date parsed | The header date | none | If the file name starts with `YYYY-MM-DD-` with a different date: `file name date <x> differs from header date <y>; using header` (FR-EXT-13) |
| No parseable header date; file name starts with a valid `YYYY-MM-DD` | The file-name date | `meeting_date_inferred` | `meeting date missing or unparseable ('<text>'); inferred <date> from file name` |
| Neither | unknown | `meeting_date_unknown` | `no meeting date found` |

### SP-ING-12 Attendees (FR-EXT-14)
Source: front-matter `attendees`, else the first `Attendees:` line (case-insensitive, same placement rule as SP-ING-10), split on commas and trimmed. Empty entries are dropped. If there are none, the list is empty and warning `no attendees listed` is added. Attendee names are stored as written; they feed the roster (core SP-CORE-08).

### SP-ING-13 Note record
Contains: canonical path, SHA-256 of the raw file bytes, title, meeting date (or unknown), meeting-date flags, attendees, warnings, and `last_ingested` (updated only when the hash changes or the record is new, SP-ING-30). A file with valid structure but zero action items still gets a note record (its attendees count toward the roster), and is reported as `0 items` (FR-ING-07).

---

## 6. Detecting action items

### SP-ING-14 Excluded regions (FR-EXT-23)
Nothing inside an excluded region can become an occurrence. The scanner walks the lines top to bottom, keeping this state:

| Region | Starts | Ends |
|---|---|---|
| Front matter | SP-ING-08 | Closing `---` |
| Fenced code block | A line whose first non-space characters are three or more backticks, or three or more tildes | A later line starting with at least as many of the same fence character. An unclosed fence runs to the end of the file |
| HTML comment | `<!--` anywhere in a line | The next `-->`. Comments can span lines; text outside the comment on the same line is still considered |
| Blockquote | A line whose first non-space character is `>` | That line only (each line is tested) |

Fenced-code state is evaluated first; inside a fence, comment markers and `>` are ordinary text. Excluded lines are traced under `--verbose` (SP-ING-33).

### SP-ING-15 Task-list lines (FR-EXT-20a, FR-EXT-24)
A line outside excluded regions matching: optional indentation, a bullet `-`, `*` or `+`, one space, `[ ]`, `[x]` or `[X]`, one space, then text. `[ ]` means open, `[x]`/`[X]` means done. The kind is `task`.

If the text after the checkbox is empty, the line is not an occurrence; warning `line <n>: empty checklist item ignored` (CL-13).

### SP-ING-16 `ACTION:` lines (FR-EXT-20b)
A line outside excluded regions whose first non-space characters are `ACTION:` (case-insensitive) followed by text. The occurrence is open. Kind `action_line`. Empty text is handled as in SP-ING-15.

### SP-ING-17 Table rows (FR-EXT-20c, CL-09)
- A **table** is a header row (cells separated by `|`), an immediately following separator row (`|---|---|`), and the data rows that follow until the first line that does not start with `|`.
- Only tables whose header contains an **Owner** column and an **Action** or **Task** column (case-insensitive, trimmed) are action tables. Others are ignored.
- Each data row of an action table is one occurrence, kind `table_row`: owner text from the Owner cell, description from the Action/Task cell.
- Optional **Due** column: its cell is read as a bare date expression (the SP-ING-24 grammar without a marker). Non-empty but unrecognised text gives no date and flag `date_unresolved`. Without a Due column, due-phrase extraction (SP-ING-22) runs on the Action/Task cell.
- Optional **Status** column: its meaning is **not defined by the requirements**. v1 marks a row checked only if the cell is `done`, `x`, `[x]` or `complete(d)` (case-insensitive); anything else is open. *(Pending CL-09.)*
- A row with an empty Owner cell is unassigned; a row with an empty Action cell is ignored with a warning.

### SP-ING-18 Whole-document detection (FR-EXT-21, FR-EXT-22)
Detection applies to the entire document, not only under an "Action items" heading. Nested (indented) task lines are independent occurrences; no parent link is stored (parent item ID is deferred, SP-ING-35).

### SP-ING-19 Lines without an owner pattern (FR-EXT-26)
A detected occurrence whose text has no recognisable owner (SP-ING-21 step 3) is still ingested: owner kind `unassigned` with empty owner text, and the whole text is the description.

### SP-ING-20 Occurrence content (FR-EXT-25)
Each occurrence stores the fields of core SP-CORE-02: file, line, raw line (normalised line endings), kind, checkbox state, owner text, collaborator text, description, due text, resolved due value, and its note reference.

---

## 7. Splitting a detected line

The text under analysis, `T`, is: for `task` lines, the text after the checkbox; for `action_line`, the text after `ACTION:`; for `table_row`, handled per SP-ING-17.

### SP-ING-21 Owner text (FR-EXT-30)
1. **Handle form.** If `T` starts with `@<word>` followed by `:` or ` to `, the owner text is `@<word>` and the rest (after the colon or ` to `) is the remainder.
2. **`<Owner> to` form.** Otherwise find the first occurrence of the word `to` (case-insensitive) surrounded by spaces. The text before it, trimmed, is a candidate owner expression. It is valid only if it matches:
   - `Group` keyword: `Everyone`, `Team`, `All`
   - `Unassigned` keyword: `Someone`, `TBD`, `Owner`, `Nobody`
   - `NameList`, optionally followed by `(with NameList)`

   where `NameList` is one or more names joined by `&` or the word `and`. A **name** is one to three words, each starting with an uppercase letter, where the last may be a single uppercase initial with an optional period (`Priya N.`). Keywords are matched case-insensitively. (CL-13: names starting with a lowercase letter are not recognised.)
3. **No match.** If neither form applies, there is no owner text: the occurrence is unassigned (SP-ING-19) and the remainder is the whole of `T`.

The result is owner text (the names/keywords as written, without the `(with …)` clause), collaborator text (the content of `(with …)`, if any), and the remainder after the owner's ` to `.

| Input `T` | Owner text | Collaborator text | Remainder |
|---|---|---|---|
| `Priya N. to send revised quote to Acme — by Friday` | `Priya N.` | | `send revised quote to Acme — by Friday` |
| `@anita: audit colour contrast on the dashboard by Mon` | `@anita` | | `audit colour contrast on the dashboard by Mon` |
| `Anita & Rahul to agree on the component API by Wednesday` | `Anita & Rahul` | | `agree on the component API by Wednesday` |
| `Lena (with Priya) to collect user feedback … by 2026-09-25` | `Lena` | `Priya` | `collect user feedback … by 2026-09-25` |
| `Everyone to review the prototype before the next review` | `Everyone` | | `review the prototype before the next review` |
| `TBD to write the design-system changelog` | `TBD` | | `write the design-system changelog` |
| `Sam chased the vendor` | (none) | | `Sam chased the vendor` (unassigned) |

### SP-ING-22 Due phrase (FR-EXT-31, FR-EXT-32)
Applied to the remainder (or the Action cell, SP-ING-17).

1. **Markers** (case-insensitive, whole words): `by`, `due`, `due by`, `on`, `before`, `deadline` (an optional colon after the marker is allowed).
2. **Search from the right.** For each marker occurrence, from the rightmost to the leftmost, take the text after the marker up to the end of the line, trimmed of trailing punctuation (`.`, `,`, `;`). If that text is a complete **date expression** (SP-ING-24 grammar), the phrase is the marker plus that text, and the search stops.
3. **Event-relative** (CL-15). If no marker produced a date expression, and the **rightmost** `before` marker is followed by non-empty text that is not a date expression, the phrase is that `before …` text; it is stored as an unresolved due (SP-ING-24, rule DR-15).
4. **Bare trailing** (FR-EXT-31). If steps 2 and 3 found nothing and the remainder ends, as whole words, with `EOD tomorrow`, `tomorrow`, `today` or `EOD`, that ending is the phrase (without a marker).
5. `from <date>` and `for <date or month>` are **never** markers (FR-EXT-32, D-10). A marker followed by something that is not a date expression (e.g. `by 10%`) is skipped and the search continues leftwards.

Examples: `…cut cloud costs by 10% — proposal by 2026-10-09` → phrase `by 2026-10-09`. `…freeze invoice edits from 9 Oct` → no phrase. `…snapshot the production DB before cutover` → phrase `before cutover` (unresolved). `…circulate the offsite summary tomorrow` → bare phrase `tomorrow`.

### SP-ING-23 Description (FR-EXT-33)
Remainder with the due phrase removed, then trimmed of leading/trailing whitespace and of trailing separators (`—`, `–`, `-`, `,`, `;`, `:`). The raw line is always retained in the occurrence. If the description would be empty, the trimmed remainder before due-phrase removal is used.

---

## 8. Dates

### SP-ING-24 Due-date resolution (FR-DAT-01..03, D-4; requirement §7.1)

**Date expression grammar** (case-insensitive; the expression must match **completely** after trimming; extra words such as `Friday afternoon` do not match, CL-13):

| Form | Examples |
|---|---|
| ISO | `2026-09-08` |
| Day-month | `10 Sep`, `2 Oct`, `15 October`, `16 Sep 2026` |
| Month-day | `Oct 3rd`, `Oct 5th`, `October 15` |
| Weekday + day-month | `Wed 16 Sep`, `Saturday 10 Oct`, `Wed, 16 Sep` |
| Weekday | `Friday`, `Fri`, `Wed`, `Mon` (also `Tues`, `Thur`, `Thurs`) |
| `next` weekday | `next Tuesday` |
| Day keywords | `today`, `EOD`, `end of day`, `tomorrow`, `EOD tomorrow` |
| Week/month ends | `end of week`, `end of this week`, `end of next week`, `end of month`, `end of the month`, `end of October` |
| Mid-month | `mid-October`, `mid October` |

**Resolution rules**, with D = the meeting date and weeks starting on Monday:

| Rule | Expression | Result | Flags |
|---|---|---|---|
| DR-01 | ISO date, valid | That date | none |
| DR-02 | ISO date, impossible (`2026-02-30`) | No date; raw text kept | `date_invalid` |
| DR-03 | Day-month / month-day without a year | Date in D's year. If that date is more than 60 days **before** D, use the following year | none |
| DR-04 | Day-month / month-day with a year | Exactly that date | none |
| DR-05 | Weekday + day-month | As DR-03/04. If the weekday does not match the date, keep the date | `date_conflict` (only on mismatch) |
| DR-06 | Weekday | The first occurrence of that weekday **strictly after** D | none |
| DR-07 | `next` weekday | That weekday in the **following calendar week** (the week after the one containing D) | `date_ambiguous` |
| DR-08 | `today`, `EOD`, `end of day` | D | none |
| DR-09 | `tomorrow`, `EOD tomorrow` | D + 1 day | none |
| DR-10 | `end of week`, `end of this week` | The Friday of D's week; D itself if D falls after that Friday | `date_ambiguous` |
| DR-11 | `end of next week` | The Friday of the following week | `date_ambiguous` |
| DR-12 | `end of month`, `end of the month` | Last day of D's month | none |
| DR-13 | `end of <Month>` | Last day of that month (year as DR-03) | none |
| DR-14 | `mid-<Month>` | The 15th of that month (year as DR-03) | `date_approximate` |
| DR-15 | Event-relative (SP-ING-22 step 3) | No date; raw text kept | `date_unresolved` |
| DR-16 | Any D-dependent expression while D is **unknown** | No date; raw text kept | `date_unresolved` |
| DR-17 | Any D-dependent expression while D is **inferred** from the file name | Resolved against the inferred D | adds `date_inferred` |

Notes:
- DR-16/17 apply to every expression except a complete ISO date. A year-less day-month needs D's year, so it is D-dependent (CL-16).
- Flags accumulate (e.g. `next Tuesday` with an inferred D has `date_ambiguous` and `date_inferred`).
- The raw due text (marker included, e.g. `by Friday`) is always stored beside the result (FR-DAT-02).
- A phrase with a recognised marker but no occurrence of a recognised expression has no due value at all (no flags).
- The resolution is a pure function of (expression, D, D-state); it never reads Today.

---

## 9. Owners

### SP-ING-25 Owner resolution (FR-OWN-01..05, FR-OWN-07, D-6, D-8)
Owner resolution runs in the rebuild phase (SP-ING-06 step 4), after all files are parsed, because it needs the roster. It uses core's name-matching primitive (SP-CORE-09) and keyword lists (SP-CORE-10).

For each name token `X` (each name of a name list, and each collaborator name) of an occurrence in note `N`:

1. If `X` is a group keyword → kind `group`; if an unassigned keyword → kind `unassigned`.
2. **Attendee match.** `Match(X, N.attendees)`. If exactly one → that person. If more than one → **ambiguous** with those candidates. If none → step 3.
3. **Roster match.** `Match(X, roster)`, where the roster is built from all note records in the staged store (core SP-CORE-08). Exactly one → that person, plus flag `owner_inferred_from_roster`. More than one → ambiguous. None → kind `unknown` (name as written), flag `owner_unknown`.

Step 3 therefore applies whenever the note has no attendee list or the name is not among its attendees (FR-OWN-02 step 4).

Results per occurrence:

| Owner expression | Result |
|---|---|
| Single name, resolved | Owner kind `person` with that full name |
| Single name, several candidates | Kind `ambiguous` with the sorted candidates; flag `owner_ambiguous`. Never guessed (D-8) |
| Single name, no match | Kind `unknown`; flag `owner_unknown` |
| Group keyword | Kind `group` (the keyword as written) |
| Unassigned keyword, or no owner text | Kind `unassigned` |
| Name list (`A & B`) where **all** names resolved | Kind `person` with both names, sorted |
| Name list containing an ambiguous or unknown name | **Interim, pending CL-17:** kind `ambiguous`, candidates = every person any name could be, flag `owner_ambiguous`, and warning `co-owner list is partly unresolved` |

**Collaborators** (`(with …)`) are resolved the same way, and only names that resolve to exactly one person are stored (as full names). An ambiguous or unknown collaborator is not stored; warning `collaborator '<name>' not resolved` is added. Collaborators never affect the key (SP-ING-28).

The resolution depends on the whole staged store, so it is re-evaluated for **all** occurrences each run (SP-ING-26), not only for newly parsed files. That makes the result independent of the order in which files are ingested (FR-DUP-06).

---

## 10. Merging duplicates

### SP-ING-26 Grouping (FR-DUP-02, FR-DUP-06)
After resolution every occurrence has a key (SP-ING-28). Occurrences with the same key, across files or within one file, form a group, and each group becomes one item.

Each group is matched to a stored item **by key** (FR-ID-01). A match keeps the item's `id`, `created`, `overrides` and `orphaned` history; no match creates a new item (SP-ING-29).

Known limitation (CL-18): matching is by key only. If a roster change alters how an owner resolves, the key changes, so the old item is orphaned and a new one created.

### SP-ING-27 Item derivation: latest wins (FR-DUP-03, FR-DUP-04, D-3, CL-10)
Order a group's occurrences by: meeting date ascending, with occurrences whose meeting date is **unknown** placed **before** all dated ones; then file path ascending (byte order); then line ascending. The **latest** occurrence is the last in this order. It is the **governing occurrence**.

| Item field | Derived from |
|---|---|
| `description`, `collaborators` | The governing occurrence (CL-10) |
| `owner` and owner flags | The governing occurrence's resolution (all occurrences of a group share the same owner identity by construction, SP-ING-28) |
| Note-derived state | The governing occurrence's checkbox: checked → `done`, unchecked → `open` (a later unchecked box reopens an item, Q-3 default) |
| `completion` (when done from notes) | Source `note`, the governing occurrence, and its meeting date |
| `due` | The latest occurrence **in this order** whose due value has a resolved date (FR-DUP-03). Earlier due dates remain visible in the occurrences |
| Due raw text and flags | Those of the occurrence that supplied `due`. If no occurrence has a resolved date but some has due text, the latest such occurrence's raw text and flags (e.g. `date_unresolved`) are kept with no date |
| `flags` | Owner flags of the governing occurrence, plus the due flags above |
| `occurrences` | All of them, ordered as defined, so the history is complete |
| `updated` | Set (to the injected clock) only when some other field changed in this run |

Occurrences with an unknown meeting date never override dated ones, because they sort first. Same-date ties are broken by file path (FR-DUP-04).

Example: *Priya Nair, send the revised quote to Acme* — 09-01 `[ ]` due 09-04; 09-08 `[ ]` due 09-11; 09-15 `[x]` no due. Governing = 09-15 → `done`; due = 09-11 (latest resolved due); three occurrences.

### SP-ING-28 Duplicate key (FR-DUP-01, CL-14)
Key = `<owner identity>` + `|` + `<normalised description>`.

**Owner identity** (not affected by manual overrides, SP-ING-31):

| Owner kind | Identity |
|---|---|
| `person` | Lower-cased full names, sorted, joined by `+` |
| `ambiguous` | `ambiguous:` + lower-cased candidate names, sorted, joined by `+` |
| `group` | `group` (whatever the keyword) |
| `unassigned` | `unassigned` |
| `unknown` | `unknown:` + the lower-cased name as written |

**Normalised description:** lower-case; remove the whole words `a`, `an`, `the`; replace every character that is not a letter or digit (punctuation, dashes, apostrophes) with a space; collapse runs of whitespace; trim.

No fuzzy matching (FR-DUP-05): `share first wireframes` and `share updated wireframes` remain distinct items.

### SP-ING-29 IDs for new items (FR-ID-01, CL-02)
New items receive IDs from core's allocator (SP-CORE-16). Within one run, new items are numbered in this order: their earliest occurrence's meeting date ascending (unknown first), then file path, then line. This makes a single run's numbering independent of how the folder was enumerated. IDs are **stable once assigned**; they are not guaranteed to be identical if the same files are ingested in different batches or orders (item *content* is, SP-ING-26).

---

## 11. Re-ingest, orphaning, idempotency

### SP-ING-30 Behaviour across runs (FR-ING-09, FR-ING-10)
- **Idempotency.** A run over unchanged files must leave the store content identical. Therefore `last_ingested` and `updated` change only when something actually changed; and if the staged store equals the loaded one, no save (and no backup) is performed. The report then shows `0 new, 0 updated`.
- **Changed file** (the stored hash differs): all occurrences from that file are removed, the new ones added, and everything is rebuilt (SP-ING-06 step 4).
- **Orphaning.** An item that has **no** occurrence left after a rebuild, because the only files that contained it were re-ingested with different content, is marked `orphaned` and keeps its previous occurrences as last-known history. Orphaned items are reported (ID, description). They are never deleted.
- **Revival.** If a later run produces an occurrence with an orphaned item's key, the item is un-orphaned and its occurrences are replaced by the real ones.
- **Files not in the folder.** An already-stored file that is absent from this run's folder keeps its occurrences and items unchanged (Q-4 default). Only changed files cause orphaning.
- **A previously ingested file that is now skipped** (e.g. emptied or corrupt): its stored record and items are left untouched and the report adds warning `previously ingested; stored items retained` (CL-19).

### SP-ING-31 Manual overrides (FR-DON-04, FR-OWN-08)
Overrides (`done`, `owner`) are made by the `done` module and live in the item. During rebuild they are applied last:

- **Done override.** The item's state is `done` and completion source is `cli`, regardless of the governing occurrence. If the governing occurrence is unchecked, the run emits warning `item #<id> was marked done manually but <file> still shows it open` and **does not reopen** it.
- **Owner override.** The effective owner is the assigned person (kind `person`). The item's key is unchanged (it keeps matching its occurrences). The owner flags `owner_ambiguous`, `owner_unknown` and `owner_inferred_from_roster` are cleared.

---

## 12. Report and output

### SP-ING-32 Report (FR-ING-12, FR-ING-13, CL-11)
**Per file**, in processing order (lexicographic): path, status `ingested` / `skipped` / `ignored` (ignored files appear only with `--verbose`), skip reason, number of occurrences found (`N items`; `0 items` is valid), and warnings.

**Summary**:
- files scanned (candidates), ingested, skipped
- items: new, updated, unchanged, merged
- orphaned items (ID and description)
- flagged items: ambiguous owner, unassigned owner, and date issues

Definitions (CL-11, pending): *new* = items created in this run; *updated* = existing items whose content changed; *unchanged* = existing items not touched; *merged* = occurrences parsed in this run minus the number of distinct items they map to; *ambiguous owner* = items with `owner_ambiguous`; *unassigned* = items of owner kind `unassigned`; *inferred date* = items with any of `date_inferred`, `date_ambiguous`, `date_approximate`, `date_conflict`; *unresolved date* = items with `date_unresolved` or `date_invalid`. Flag counts cover all non-orphaned items in the store after the run.

**Text format** (stdout), in this shape:
```
2026-09-01-quote-portal-kickoff.md   ingested  4 items
2026-09-09-notes-final-v2.md         skipped   empty file
scratch.md                           skipped   binary or invalid UTF-8
untitled.md                          ingested  2 items
    warning: no title found; using file name
    warning: no meeting date found
    warning: no attendees listed

Files: 35 scanned, 33 ingested, 2 skipped
Items: <n> new, <n> updated, <n> unchanged, <n> merged
Flagged: <n> ambiguous owner, <n> unassigned, <n> inferred date, <n> unresolved date
```
(Counts are placeholders; exact expected values for the sample corpus are in [testcases.md](testcases.md).)
Warnings are also written to stderr (core SP-CORE-22) when not in `--json` mode; the report lines above are stdout.

**`--json`:** one document `{files: [{path, status, reason, items, warnings}], summary: {...}, orphaned: [{id, description}], warnings: [...]}`, ordered as above (core SP-CORE-25).

**Exit codes:** 0 when the run completes, even with skipped files (FR-ING-13) · 1 on persistence/lock/store errors · 2 for an invalid folder or arguments.

### SP-ING-33 Verbose trace (NFR-09)
With `--verbose`, for every line of every parsed file a line of the form `trace: <file>:<line>: <decision>` is written to stderr, where the decision is one of `action item (<kind>)`, `excluded (<region>)`, `table header`, `not an action item`, plus follow-up trace lines stating how the owner text, due phrase, date and owner were resolved and why (e.g. `due: 'by Friday' -> 2026-09-04 (DR-06)`; `owner: 'Rahul' -> ambiguous {Rahul Mehta, Rahul Verma} (SP-ING-25 step 2)`).

---

## 13. Non-functional

### SP-ING-34 Performance and robustness (NFR-03, NFR-05)
- Ingesting 1,000 notes of up to 100 KB each completes in under 5 seconds on a developer laptop. Each file is read once; rebuilding is linear in the number of occurrences (map-based grouping).
- No panic escapes: SP-ING-05 and core SP-CORE-26.
- Determinism (core SP-CORE-30): ordering of files, occurrences, items and report lines never depends on map iteration or directory order.

### SP-ING-35 Deferred (not specified in v1, per CL-01)
`--strict`, parent item ID for nested tasks, `--suggest-duplicates`, recursive ingest (Q-5, `--recursive`), `ingest` of single files.

---

## 14. Traceability

| Requirement | Spec items |
|---|---|
| FR-ING-01, FR-ING-03 | SP-ING-03 |
| FR-ING-02 | SP-ING-02 |
| FR-ING-04 | SP-ING-04, SP-ING-05 |
| FR-ING-05 | SP-ING-04 |
| FR-ING-06, D-7 | SP-ING-09..12 (warn-don't-skip) |
| FR-ING-07 | SP-ING-13 |
| FR-ING-08 | SP-ING-07..28 |
| FR-ING-09 | SP-ING-30 |
| FR-ING-10 | SP-ING-30 |
| FR-ING-11 | SP-ING-06 |
| FR-ING-12 | SP-ING-32 |
| FR-ING-13 | SP-ING-05, SP-ING-32 |
| FR-EXT-01 | SP-ING-07 |
| FR-EXT-02 | SP-ING-08 |
| FR-EXT-10 | SP-ING-09 |
| FR-EXT-11 | SP-ING-10 |
| FR-EXT-12, FR-EXT-13, D-11 | SP-ING-11 |
| FR-EXT-14 | SP-ING-12 |
| FR-EXT-15 | core SP-CORE-08; used in SP-ING-25 |
| FR-EXT-20 | SP-ING-15, SP-ING-16, SP-ING-17 |
| FR-EXT-21, FR-EXT-22 | SP-ING-18 |
| FR-EXT-23 | SP-ING-14 |
| FR-EXT-24 | SP-ING-15 |
| FR-EXT-25 | SP-ING-20 |
| FR-EXT-26 | SP-ING-19 |
| FR-EXT-30 | SP-ING-21 |
| FR-EXT-31, FR-EXT-32, D-10 | SP-ING-22 |
| FR-EXT-33 | SP-ING-23 |
| FR-DAT-01, FR-DAT-02, D-4 | SP-ING-24 |
| FR-DAT-03 | SP-ING-24 (flags stored); display in list / followup specs |
| FR-OWN-01..05, FR-OWN-07, D-6, D-8 | SP-ING-25 (kinds in core SP-CORE-03) |
| FR-DUP-01 | SP-ING-28 |
| FR-DUP-02 | SP-ING-26 |
| FR-DUP-03, FR-DUP-04, D-3 | SP-ING-27 |
| FR-DUP-05 | SP-ING-28 |
| FR-DUP-06 | SP-ING-25, SP-ING-26, SP-ING-29 |
| FR-ID-01 | SP-ING-26, SP-ING-29 |
| FR-DON-04 (ingest side) | SP-ING-31 |
| NFR-03 (ingest), NFR-05 | SP-ING-34 |
| NFR-09 | SP-ING-33 |
| Q-3, Q-4 (defaults) | SP-ING-27, SP-ING-30 |

## 15. Open clarifications affecting this module
See the [clarification log](../README.md#6-clarification-log): CL-02, CL-05, CL-09, CL-10, CL-11, CL-13, CL-14, CL-15, CL-16, CL-17, CL-18, CL-19.
