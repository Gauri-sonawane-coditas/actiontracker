# core: Specification

| | |
|---|---|
| **Module** | `core` (shared foundation) |
| **Status** | Draft for review |
| **Source** | [requirement.md](../../requirement.md) v1.0 (approved) |
| **Related** | [plan.md](plan.md) · [testcases.md](testcases.md) · [specs/README.md](../README.md) |

## 1. Purpose

`core` holds everything that more than one feature needs: the domain model, status derivation, the persistent store, the people roster with name matching, CLI-level date parsing, configuration, and the root command with its global flags, exit codes and error conventions.

Features (`ingest`, `list`, `done`, `followup`) depend on `core`. `core` depends on no feature.

### 1.1 In scope
- Domain model: action item, occurrence, note record, owner, flags, status
- Displayed-status derivation at Today
- Today resolution
- Strict CLI date parsing (`YYYY-MM-DD`, `today`, `tomorrow`)
- Roster and name-matching primitives; looking up a person from user input
- Store: location, format, load, atomic save, backup, lock, ID allocation
- Configuration: file, env vars, flags, precedence
- Root command: subcommand registration, global flags, help, version
- Error taxonomy → exit codes; error-message format; output-stream rules; JSON output conventions
- Top-level panic safety; verbose plumbing

### 1.2 Out of scope (owned elsewhere)
- Parsing Markdown and meeting-date formats, and resolving relative due dates (`ingest`)
- Owner-resolution *order* for note text (`ingest`; it uses the primitives defined here)
- Merging and duplicate keys (`ingest`)
- Filtering and rendering lists (`list`), marking done and assigning (`done`), email (`followup`)

---

## 2. Domain model

### SP-CORE-01 Action item
An action item carries the following fields (NFR-STO-07):

| Field | Description |
|---|---|
| `id` | Positive integer, unique, never reused (SP-CORE-16) |
| `key` | Duplicate key computed by `ingest` (FR-DUP-01) |
| `owner` | Owner value (SP-CORE-03) |
| `collaborators` | List of resolved full names (FR-OWN-07), may be empty |
| `description` | Task text, taken from the governing occurrence (see ingest SP-ING-27) |
| `due` | Due date value (SP-CORE-04) or none |
| `state` | Stored state: `open` or `done` |
| `completion` | When done: source (`note` or `cli`), date, and source occurrence if `note` |
| `overrides` | Manual overrides: `done` (date) and `owner` (assigned person + date). Empty by default |
| `orphaned` | Boolean (FR-ING-10) |
| `occurrences` | List of occurrence records (SP-CORE-02), at least one |
| `flags` | Set of item-level flags (SP-CORE-05) |
| `created`, `updated` | Timestamps from the injected clock (SP-CORE-07) |

### SP-CORE-02 Occurrence
One appearance of an action item in one note (FR-EXT-25):

| Field | Description |
|---|---|
| `file` | Canonical path of the source note |
| `line` | 1-based line number |
| `raw` | Raw line text, after line-ending normalisation |
| `kind` | `task`, `action_line` or `table_row` |
| `checked` | Boolean checkbox state (`ACTION:` lines are unchecked) |
| `owner_text` | Owner text exactly as written (empty if none) |
| `collaborator_text` | Text of a `(with …)` clause, if present |
| `description` | Description extracted by `ingest` |
| `due_text` | Due phrase as written, or empty |
| `due` | Resolved due-date value or none, with flags |
| `meeting` | Reference to the note record (SP-CORE-02a) |

### SP-CORE-02a Note record
One record per ingested file: canonical path, content hash, title, meeting date (or unknown), meeting-date flags, attendees (ordered list of names as written), last-ingested timestamp, and warnings. Note records are the source of the roster (SP-CORE-08).

### SP-CORE-03 Owner value
An owner has a **kind** and kind-specific data (FR-OWN-01, FR-OWN-05):

| Kind | Data | Example |
|---|---|---|
| `person` | One or more resolved full names, sorted | `Rahul Verma`; `Anita Desai, Rahul Mehta` |
| `ambiguous` | Text as written + candidate full names (≥ 2), sorted | `Priya` → `Priya Nair, Priya Shah` |
| `group` | Keyword as written (`Everyone`, `Team`, `All`) | `Everyone` |
| `unassigned` | Keyword as written, or empty | `Someone`, `TBD` |
| `unknown` | Name as written, not matching any roster person | `Alex` |

**Display text** (used by `list` and `followup`):
- `person`: names joined with ` & `
- `ambiguous`: candidates joined with ` / `
- `group`: the keyword as written
- `unassigned`: `(unassigned)`
- `unknown`: the name as written

### SP-CORE-04 Due-date value
A resolved date (calendar date, no time), the raw due text, and zero or more date flags (FR-DAT-02). An occurrence with no due phrase has no due value. An occurrence whose due phrase could not be resolved has no date, but keeps the raw text and the flag `date_unresolved` or `date_invalid`.

### SP-CORE-05 Flags
The closed set of flags:

| Flag | Level | Meaning | Set by |
|---|---|---|---|
| `meeting_date_inferred` | note | Date taken from the filename | ingest |
| `meeting_date_unknown` | note | No meeting date available | ingest |
| `date_invalid` | due | An impossible date was written | ingest |
| `date_conflict` | due | Weekday and date disagree | ingest |
| `date_ambiguous` | due | Default interpretation applied (§7.1 of the requirements) | ingest |
| `date_approximate` | due | Fuzzy period, e.g. `mid-October` | ingest |
| `date_unresolved` | due | Event-relative, or no meeting date | ingest |
| `date_inferred` | due | Resolved against a filename-inferred meeting date | ingest |
| `owner_ambiguous` | item | Several candidates | ingest |
| `owner_inferred_from_roster` | item | Resolved via the roster, not attendees | ingest |
| `owner_unknown` | item | Name not in the roster | ingest |

Flags from the governing due value and the owner resolution are copied to the item, so `list` and `followup` can read them without walking occurrences.

---

## 3. Status and time

### SP-CORE-06 Displayed status
Displayed status is **derived at query time** and never stored (§7.4, FR-DAT-04, D-9):

| Condition (evaluated in order) | Displayed status |
|---|---|
| `state = done` | `done` |
| `state = open` and the item has a due date and `due < Today` | `overdue` |
| otherwise | `open` |

An item due exactly on Today is `open`. An item with no due date is never `overdue`. The three displayed statuses are mutually exclusive. `orphaned` is independent of status; features decide whether to show orphaned items.

### SP-CORE-07 Today and clock
- **Today** is resolved in this order (FR-CLI-02): the `--today` flag, then `ACTIONTRACK_TODAY`, then the current date in the **system local timezone** (CL-07, pending).
- The value must be a strict `YYYY-MM-DD` (SP-CORE-07a). An invalid value is a usage error (exit 2) naming the flag or env var.
- A single injected clock supplies Today and all timestamps written to the store. When Today is overridden, timestamps are that date at 00:00 local time, so output is reproducible (NFR-04, CL-12, pending).

### SP-CORE-07a CLI date parsing
Shared parser for date values typed by the user (used by `--today` and `list --due-before`, FR-LST-06):

| Input | Result |
|---|---|
| `YYYY-MM-DD` that is a real calendar date | That date |
| `today` / `tomorrow` (case-insensitive) | Today / Today + 1 |
| Anything else, including impossible dates (`2026-02-30`, `2026-13-01`) and phrases (`next week`) | Usage error, exit 2 |

`today`/`tomorrow` are not accepted for `--today` itself; that would be circular.

---

## 4. People

### SP-CORE-08 Roster
The roster is the set of distinct full names found in the attendee lists of **all note records in the store** (FR-EXT-15). Names are compared case-insensitively after trimming whitespace and punctuation (FR-OWN-06). For display, the first-seen spelling is kept, ordered by canonical file path.

For the sample corpus, the roster has 9 people: Anita Desai, Karan Joshi, Lena Fischer, Meera Iyer, Priya Nair, Priya Shah, Rahul Mehta, Rahul Verma, Sam Okafor.

### SP-CORE-09 Name-matching primitive
**Match(token, candidates)** returns the subset of `candidates` (full names) that the token matches. All comparisons are case-insensitive and ignore surrounding whitespace and punctuation, including a leading `@` and trailing `:` (FR-OWN-06).

| Token form | Matches a candidate when |
|---|---|
| Full name (two or more words, e.g. `Priya Nair`) | The full names are equal |
| First name + initial (`Priya N.` / `Priya N`) | First names are equal and the surname starts with the initial |
| Single word (`Priya`, `@anita`) | It equals the candidate's first name |

Matching is attempted in the table's order: the first form that applies to the token's shape is the only one used. The primitive does not decide *which* candidate set to use; `ingest` applies attendees first, then the roster (FR-OWN-02).

### SP-CORE-10 Keywords
Owner keywords are recognised case-insensitively (FR-OWN-01):
- **Group:** `everyone`, `team`, `all`
- **Unassigned:** `someone`, `tbd`, `owner`, `nobody`

### SP-CORE-11 Person lookup from user input
**LookupPerson(text)** is used by `list --owner`, `followup <owner>` and `assign`. It returns one of:

| Result | When |
|---|---|
| `group` | Text is a group keyword (also `group`) |
| `unassigned` | Text is an unassigned keyword (also `unassigned`) |
| `person(name)` | Exactly one roster match (SP-CORE-09) |
| `ambiguous(candidates)` | More than one roster match |
| `none` | No roster match |

Each feature maps these results to its own behaviour and exit codes.

---

## 5. Store

### SP-CORE-12 Location
Store path precedence: `--store` flag, then `ACTIONTRACK_STORE`, then the default (NFR-STO-01):

| OS | Default |
|---|---|
| Linux / BSD | `$XDG_DATA_HOME/actiontrack/store.json`, else `~/.local/share/actiontrack/store.json` |
| macOS | `~/Library/Application Support/actiontrack/store.json` |
| Windows | `%LocalAppData%\actiontrack\store.json` |

### SP-CORE-13 Format
A single UTF-8 JSON document (design decision DD-1, per NFR-STO-01) with these top-level members:
- `schema_version` (integer, starts at 1)
- `next_id`
- `notes` (note records)
- `items` (action items, each with its occurrences)

Output is pretty-printed with stable key and array ordering: items by `id`, notes by path, occurrences by (meeting date, file, line). Identical content therefore gives byte-identical files (NFR-04).

### SP-CORE-14 Load
| Situation | Behaviour |
|---|---|
| File does not exist | Empty store, `next_id = 1` (NFR-STO-04) |
| Valid, `schema_version` = supported | Loaded |
| `schema_version` > supported | Exit 1: "store was written by a newer actiontrack (schema N)". The file is not modified (NFR-STO-02) |
| Unreadable, invalid JSON or structurally invalid | Exit 1 with the path and the parse error. The file is not modified. If `<store>.bak` exists, the message suggests restoring it (NFR-STO-05) |

### SP-CORE-15 Save (atomic)
A save is all-or-nothing (NFR-STO-03, FR-ING-11):
1. Create the store directory if it is missing (NFR-STO-04).
2. Write the full document to a temporary file in the same directory.
3. fsync the temporary file.
4. If a previous store exists, copy it to `<store>.bak`, replacing any older backup (NFR-STO-05).
5. Rename the temporary file over the store, then fsync the directory where the OS supports it.

On any failure: remove the temporary file, leave the previous store **unchanged**, and return a persistence error (exit 1, AC-66).

### SP-CORE-16 ID allocation
`next_id` is persisted. A new item gets `next_id`, and `next_id` is then incremented. IDs are never decremented or reused, even when items become orphaned (FR-ID-01).

### SP-CORE-17 Locking
Commands that modify the store (`ingest`, `done`, `assign`) take an exclusive advisory lock on `<store>.lock` for the whole load → modify → save cycle. Read-only commands (`list`, `followup`) do not lock; atomic rename guarantees they see a complete file.

If the lock is held, the writer retries for up to **5 seconds** (CL-04, pending) and then exits 1: "store is locked by another actiontrack process" (NFR-STO-06).

---

## 6. Configuration

### SP-CORE-18 Sources and precedence
Configuration file path precedence (FR-CLI-02): `--config` flag, then `ACTIONTRACK_CONFIG`, then the default `$XDG_CONFIG_HOME/actiontrack/config.json` (or the OS equivalent). The format is JSON (CL-03, pending).

- A missing **default** file means an empty configuration.
- A missing file given **explicitly** (flag or env) is a usage error, exit 2.
- An unparseable file, or an unknown key or wrong type, is a usage error (exit 2) naming the key.

### SP-CORE-19 Keys
| Key | Type | Default | Used by | Requirement |
|---|---|---|---|---|
| `email.domain` | string | none | followup | FR-EML-11 |
| `email.address_template` | string | `{first}.{last}@{domain}` | followup | FR-EML-10 |
| `email.overrides` | map: full name → address | empty | followup | FR-EML-12 |
| `email.body_template` | path to template file | built-in template | followup | FR-EML-21 (CL-08, pending) |
| `ingest.max_file_bytes` | integer | 5 242 880 (5 MB) | ingest | FR-ING-05 |

No other keys exist in v1.

---

## 7. Command-line shell

### SP-CORE-20 Root command
- Binary name: `actiontrack` (FR-CLI-01).
- Subcommands: `ingest`, `list`, `done`, `assign`, `followup`, `help`. `assign` is included under CL-01, pending confirmation. Each subcommand is registered by its feature module.
- `--version` prints the version and exits 0. `--help` / `help <cmd>` prints help and exits 0.
- **Global flags:** `--store`, `--config`, `--today`, `--verbose` (FR-CLI-02). They are valid before or after the subcommand name.

### SP-CORE-21 Usage errors
These print `error: <message>` and the subcommand's usage to **stderr**, then exit **2** (FR-CLI-03):
- No subcommand
- Unknown subcommand
- Unknown flag
- Missing required argument
- Extra positional argument
- Invalid flag value

Each feature declares its arguments and flags. `core` performs the generic checks and reports errors in this format.

### SP-CORE-22 Output streams
Normal output (tables, reports, previews, JSON) goes to **stdout**. Warnings (`warning: …`), errors (`error: …`) and verbose traces go to **stderr** (FR-CLI-04).

### SP-CORE-23 Exit codes
Features return categorised errors, and `core` maps them to exit codes (FR-CLI-06):

| Category | Exit code |
|---|---|
| success (warnings allowed) | 0 |
| runtime: I/O, store, persistence, lock | 1 |
| usage / validation | 2 |
| not found | 3 |
| ambiguous input | 4 |

### SP-CORE-24 Error messages
Every error message names the offending input and, where one exists, gives a next step (FR-CLI-07). Example: `error: owner 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name.`

### SP-CORE-25 JSON output
When a command offers `--json` (FR-CLI-05):
- stdout contains exactly one JSON document.
- Field names are snake_case, dates are `YYYY-MM-DD`, and absent values are `null`.
- Output is deterministic: arrays are ordered as the command specifies, and object keys are in a fixed order.

Human-oriented messages go to stderr.

### SP-CORE-26 Panic safety
An unexpected panic that escapes a command is recovered at the top level. It prints `error: internal error: <message>` (plus a stack trace only with `--verbose`) and exits 1. No raw panic reaches the user (NFR-05).

### SP-CORE-27 Verbose
`--verbose` enables trace output on stderr. Features decide what to trace; `ingest` traces per-line decisions under NFR-09.

### SP-CORE-28 Help
Every subcommand's help includes a one-line summary, usage, flags, and at least one example (NFR-08).

---

## 8. Non-functional

### SP-CORE-29 Build and dependencies
- Go ≥ 1.22, `CGO_ENABLED=0`, a single static binary for linux/darwin/windows (NFR-01).
- Allowed third-party dependencies: a CLI framework, a YAML parser (for `ingest`), and terminal-size detection (for `list`). Nothing else without review (NFR-02).
- No network access anywhere in the binary (NFR-02, FR-EML-01).

### SP-CORE-30 Determinism
No output, store content or ID assignment may depend on map iteration order, wall-clock time (other than via the injected clock) or file-system enumeration order (NFR-04).

---

## 9. Traceability

| Requirement | Spec items |
|---|---|
| FR-CLI-01 | SP-CORE-20 |
| FR-CLI-02 | SP-CORE-07, SP-CORE-12, SP-CORE-18, SP-CORE-20 |
| FR-CLI-03 | SP-CORE-21 |
| FR-CLI-04 | SP-CORE-22 |
| FR-CLI-05 | SP-CORE-25 (convention; per-command use in list / followup / ingest) |
| FR-CLI-06 | SP-CORE-23 |
| FR-CLI-07 | SP-CORE-24 |
| FR-DAT-04, §7.4, D-9 | SP-CORE-06 |
| FR-LST-06 (date parsing) | SP-CORE-07a |
| FR-EXT-15 | SP-CORE-08 |
| FR-EXT-25 | SP-CORE-02 |
| FR-OWN-01 | SP-CORE-03, SP-CORE-10 |
| FR-OWN-02 (matching primitives) | SP-CORE-09 |
| FR-OWN-05 (`unknown` kind) | SP-CORE-03 |
| FR-OWN-06 | SP-CORE-09 |
| FR-ID-01 | SP-CORE-16 |
| FR-ING-11 (atomic save) | SP-CORE-15 |
| FR-ING-05 (size limit config) | SP-CORE-19 |
| FR-EML-10/11/12/21 (config keys) | SP-CORE-19 |
| NFR-STO-01 | SP-CORE-12, SP-CORE-13 |
| NFR-STO-02 | SP-CORE-13, SP-CORE-14 |
| NFR-STO-03 | SP-CORE-15 |
| NFR-STO-04 | SP-CORE-14, SP-CORE-15 |
| NFR-STO-05 | SP-CORE-14, SP-CORE-15 |
| NFR-STO-06 | SP-CORE-17 |
| NFR-STO-07 | SP-CORE-01, SP-CORE-02, SP-CORE-02a |
| NFR-01, NFR-02 | SP-CORE-29 |
| NFR-04 | SP-CORE-07, SP-CORE-13, SP-CORE-30 |
| NFR-05 | SP-CORE-26 |
| NFR-08 | SP-CORE-28 |
| NFR-09 (flag) | SP-CORE-27 |
| D-5 | SP-CORE-29 |
| AC-66 | SP-CORE-15 |

## 10. Open clarifications affecting this module
See the [clarification log](../README.md#6-clarification-log): CL-01 (`assign` subcommand), CL-03 (config format/path), CL-04 (lock wait), CL-07 (timezone), CL-08 (body template format), CL-12 (timestamps under `--today`).
