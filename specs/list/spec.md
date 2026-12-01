# list: Specification

| | |
|---|---|
| **Module** | `list` (feature: `actiontrack list`) |
| **Status** | Draft for review |
| **Source** | [requirement.md](../../requirement.md) v1.0 (approved) |
| **Depends on** | [core](../core/spec.md) only |
| **Related** | [plan.md](plan.md) · [testcases.md](testcases.md) · [specs/README.md](../README.md) |

## 1. Purpose

`list` shows the stored action items, optionally filtered by owner, status and due date. It is **read-only**: it never modifies the store and never takes the writer lock.

### 1.1 In scope
Filters · sorting · table and JSON output · flag markers · width handling.

### 1.2 Out of scope
Extracting or changing items (`ingest`, `done`) · computing status (core SP-CORE-06) · name matching primitives (core SP-CORE-09) · email (`followup`).

---

## 2. Command

### SP-LST-01 Syntax
```
actiontrack list [--owner <name>] [--status open|done|overdue] [--due-before <date>]
                 [--all] [--wide] [--json]
```
No positional arguments. Plus the global flags (core SP-CORE-20). Extra positional arguments, unknown flags and missing flag values are usage errors (exit 2, core SP-CORE-21).

### SP-LST-02 Data access (NFR-STO-04, NFR-STO-06)
- Loads the store without taking the lock (core SP-CORE-17); atomic saves guarantee a complete file.
- A missing store is an empty store: the command prints `No action items match.` and exits 0. When the store holds **no items at all**, stderr also gets the hint `note: no items stored; run 'actiontrack ingest <folder>' first` (FR-CLI-07).
- Today comes from core (SP-CORE-07), so `--today` changes which items are overdue.

---

## 3. Selection

### SP-LST-03 Base set (FR-LST-01)
All items except `orphaned` ones. `--all` includes orphaned items; they are marked `orphaned` in the flags column (SP-LST-10).

### SP-LST-04 `--owner` (FR-LST-04, CL-20)
The query is normalised as in core SP-CORE-09 (case-insensitive; surrounding whitespace, leading `@` and trailing `:` ignored), then:

1. **Special values.** Core `LookupPerson` special results apply (core SP-CORE-11): the group keywords (`group`, `everyone`, `team`, `all`) select **all items whose owner kind is `group`**; the unassigned keywords (`unassigned` and those of core SP-CORE-10) select **all items of kind `unassigned`**.
2. **Names.** Otherwise an item matches when core's `Match(query, names)` returns at least one name, where `names` is taken from the item's stored (effective) owner:

| Owner kind | `names` | Notes |
|---|---|---|
| `person` | The owner's full names | Co-owned items match if **any** owner matches |
| `ambiguous` | The candidate names | **Only when the query is a single word** (a first name). A full name or `Name I.` never matches an ambiguous item |
| `unknown` | The name as written | So `--owner Alex` finds an unresolved `Alex` (FR-OWN-05) |
| `group`, `unassigned` | none | Only reachable through special values |

3. **Collaborators** are not matched (consistent with FR-OWN-07 and Q-2).

Consequences: `--owner Priya` returns items of Priya Nair, items of Priya Shah **and** items ambiguous between them; `--owner "Priya Shah"` returns only Priya Shah's own items (AC-61).

If, ignoring all other filters, the owner query matches **no item**, stderr gets `note: no action items match owner '<query>'` and the result is empty with exit 0 (FR-LST-04). An owner filter never causes a non-zero exit.

### SP-LST-05 `--status` (FR-LST-05, D-9)
Accepted values are exactly `open`, `done` and `overdue` (lower case). The filter compares against the **displayed status** from core SP-CORE-06, so the three sets are disjoint: `open` excludes overdue items. Any other value is a usage error: exit 2, `error: invalid status 'x'; use open, done or overdue`.

### SP-LST-06 `--due-before <date>` (FR-LST-06)
The value is parsed by core SP-CORE-07a (`YYYY-MM-DD`, `today`, `tomorrow`). An item matches when it has a due date **strictly earlier** than the given date. Items without a due date (including those whose due text is unresolved) never match. The filter does not consider status, so done items with an earlier due date are included. Invalid or impossible dates are usage errors (exit 2).

### SP-LST-07 Combining and empty results (FR-LST-07, FR-LST-08)
Filters combine with logical AND. An empty result prints `No action items match.` to stdout (or `[]` with `--json`) and exits 0.

---

## 4. Ordering and output

### SP-LST-08 Sort order (FR-LST-03)
Items are ordered by a rank, then by due date, then by ID:

| Rank | Items |
|---|---|
| 0 | `overdue` items |
| 1 | All other items **with** a due date (open and done) |
| 2 | Items **without** a due date |

Within a rank: due date ascending (ranks 0 and 1), then ID ascending. The same order applies to `--json`.

### SP-LST-09 Table (FR-LST-02)
Columns, left to right, separated by two spaces, with a header row:

| Column | Content |
|---|---|
| `ID` | Item ID |
| `Status` | Displayed status: `open`, `done`, `overdue` |
| `Owner` | Owner display text (core SP-CORE-03): e.g. `Rahul Verma`, `Anita Desai & Rahul Mehta`, `Priya Nair / Priya Shah`, `Everyone`, `(unassigned)` |
| `Task` | Item description |
| `Due` | `YYYY-MM-DD`, or `-` when the item has no resolved due date |
| `Source` | Meeting date and file name of the item's **latest occurrence** (the governing occurrence, ingest SP-ING-27): `<YYYY-MM-DD> <file name>`, or `unknown <file name>` when its meeting date is unknown (CL-06) |
| `Flags` | Markers from SP-LST-10, space-separated, empty if none |

### SP-LST-10 Flag markers (FR-LST-02, FR-DAT-03, CL-21)
| Item flag | Marker |
|---|---|
| `owner_ambiguous` | `owner?` |
| `owner_unknown` | `owner!` |
| `date_inferred`, `date_ambiguous`, `date_approximate`, `date_conflict` | `date~` |
| `date_unresolved`, `date_invalid` | `date?` |
| item is orphaned (only visible with `--all`) | `orphaned` |
| `owner_inferred_from_roster` | (not shown in the table; present in JSON) |

Markers appear in this order: owner marker, date marker, `orphaned`. When an item has flags from both date groups, `date?` is shown.

### SP-LST-11 Width and truncation (FR-LST-10)
- The available width is the terminal width when stdout is a terminal, otherwise **80** columns.
- Only the `Task` column is shortened. Its width is the available width minus the other columns and separators, but **at least 20**. Longer text is cut (by characters, never in the middle of a character) and ends with `…`.
- `--wide` and `--json` never truncate.
- If the other columns alone exceed the width, lines may exceed it; no other column is shortened.

### SP-LST-12 JSON (FR-LST-09, FR-CLI-05, core SP-CORE-25)
`--json` prints one array, ordered as in SP-LST-08, of objects with these members in this order:

| Member | Content |
|---|---|
| `id`, `key` | Item ID and duplicate key |
| `status` | Displayed status (derived with Today) |
| `state` | Stored state (`open` / `done`) |
| `owner` | `{kind, text, names, candidates}` (`names` for person; `candidates` for ambiguous; `text` = owner as written) |
| `collaborators` | Full names |
| `description` | Task text |
| `due` | `{date, raw_text, flags}`; `date` is `null` when unresolved |
| `flags` | Item flags (the full flag names) |
| `orphaned` | Boolean |
| `completion` | `{source, date}` or `null` |
| `overrides` | `{done, owner}` records or `null` members |
| `occurrences` | Every occurrence: `file`, `line`, `raw`, `kind`, `checked`, `owner_text`, `collaborator_text`, `description`, `due` (`{date, raw_text, flags}`), `meeting` (`{title, date, flags}`) |
| `created`, `updated` | Timestamps |

Field names are snake_case, dates `YYYY-MM-DD`, absent values `null`.

---

## 5. Errors and performance

### SP-LST-13 Errors and exit codes (FR-CLI-06)
| Situation | Result |
|---|---|
| Success, including empty results | 0 |
| Corrupt, unreadable or newer-schema store | 1 (core SP-CORE-14) |
| Invalid `--status`, invalid `--due-before`, invalid `--today`, unknown flag, extra argument | 2 |

### SP-LST-14 Performance (NFR-03)
Listing 10,000 stored items completes in under 1 second. Output is deterministic for the same store, flags and Today (NFR-04).

---

## 6. Traceability

| Requirement | Spec items |
|---|---|
| FR-LST-01 | SP-LST-03 |
| FR-LST-02 | SP-LST-09, SP-LST-10 |
| FR-LST-03 | SP-LST-08 |
| FR-LST-04 | SP-LST-04 |
| FR-LST-05, D-9 | SP-LST-05 |
| FR-LST-06 | SP-LST-06 |
| FR-LST-07, FR-LST-08 | SP-LST-07 |
| FR-LST-09 | SP-LST-12 |
| FR-LST-10 | SP-LST-11 |
| FR-DAT-03 (visible flags) | SP-LST-10 |
| FR-DAT-04 (no due is never overdue) | SP-LST-05 (via core SP-CORE-06) |
| FR-CLI-03, FR-CLI-05, FR-CLI-06 | SP-LST-01, SP-LST-12, SP-LST-13 |
| NFR-03 (list), NFR-04 | SP-LST-14 |
| NFR-STO-04, NFR-STO-06 | SP-LST-02 |
| Q-2 | SP-LST-04 (collaborators not matched) |

## 7. Open clarifications affecting this module
See the [clarification log](../README.md#6-clarification-log): CL-06 (source shown), CL-20 (`--owner` semantics), CL-21 (flag markers).
