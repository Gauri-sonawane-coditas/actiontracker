# list: Test Cases

| | |
|---|---|
| **Module** | `list` |
| **Spec** | [spec.md](spec.md) |
| **Fixture** | The store produced by `actiontrack ingest notes/` (96 items: 13 done, 7 ambiguous-owner, 3 group, 2 unassigned) plus small hand-built stores for edge cases. Counts are derived from analysis and will be confirmed against the golden store (see [ingest testcases](../ingest/testcases.md)). |
| **Conventions** | `--today 2026-10-15` unless stated. Descriptions refer to items by owner and task text, not by ID (IDs depend on ingest order). |

## A. Basics and data access

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-LST-001 | No filters | `list` on the corpus store | 96 rows; no orphaned items; header `ID Status Owner Task Due Source Flags`; exit 0 | SP-LST-03, 09 | FR-LST-01, FR-LST-02 |
| TC-LST-002 | `--all` | Store with one orphaned item (hand-built) | Default hides it; `--all` shows it with marker `orphaned` | SP-LST-03, 10 | FR-LST-01 |
| TC-LST-003 | Missing store | `--store` path that does not exist | stdout `No action items match.`; stderr hint `no items stored; run 'actiontrack ingest <folder>' first`; exit 0; no store file created | SP-LST-02 | NFR-STO-04, FR-CLI-07 |
| TC-LST-004 | Corrupt store | Truncated JSON store | exit 1; message has path and parse error | SP-LST-13 | NFR-STO-05 |
| TC-LST-005 | Argument errors | `list foo`; `list --bogus`; `list --owner` (no value); `list --status` | exit 2 each, with list usage on stderr | SP-LST-01 | FR-CLI-03 |
| TC-LST-006 | Read-only and lock-free | Hold the writer lock from another process; run `list`; compare store bytes before/after | `list` succeeds immediately; store bytes unchanged | SP-LST-02 | NFR-STO-06 |

## B. `--owner`

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-LST-010 | Full name, case-insensitive | `--owner "RAHUL mehta"` | Only items whose owner includes Rahul Mehta (including the co-owned `agree on the component API`); none ambiguous | SP-LST-04 | FR-LST-04 |
| TC-LST-011 | First name includes ambiguous | `--owner Priya` | Items of Priya Nair, items of Priya Shah, **and** the 4 Priya-ambiguous items (*sign off the cutover checklist*, *own the hiring plan…*, *circulate the go/no-go summary*, *send the slides*) | SP-LST-04 | FR-LST-04, AC-61 |
| TC-LST-012 | Full name excludes ambiguous | `--owner "Priya Shah"` | Only Priya Shah's own items; none of the 4 Priya-ambiguous items | SP-LST-04 | AC-61 |
| TC-LST-013 | Name + initial | `--owner "Priya N."` and `--owner "priya s"` | Priya Nair's items only; Priya Shah's items only; no ambiguous items in either | SP-LST-04 | FR-LST-04 |
| TC-LST-014 | Rahul first name | `--owner Rahul` | Rahul Mehta's items, Rahul Verma's items and the 3 Rahul-ambiguous items (*rebase the feature branch*, *prepare the architecture overview*, *review Anita's PR*) | SP-LST-04 | FR-LST-04 |
| TC-LST-015 | Co-owned item | `--owner Anita` and `--owner "Rahul Mehta"` | Both results contain `agree on the component API` | SP-LST-04 | FR-LST-04 |
| TC-LST-016 | Collaborators not matched | `--owner "Priya Nair"` | Does not contain `collect user feedback on the prototype` (owner Lena Fischer, collaborator Priya Nair) | SP-LST-04 | FR-OWN-07, Q-2 |
| TC-LST-017 | Unassigned | `--owner unassigned` | Exactly 2 items: `update the CRM notes`, `write the design-system changelog` | SP-LST-04 | FR-LST-04, AC-34 |
| TC-LST-018 | Group variants | `--owner group`, `--owner everyone`, `--owner team` | Each returns the same 3 group items (`review the prototype…`, `submit their Q4 goals`, `decide on the launch date`) (CL-20) | SP-LST-04 | FR-LST-04, D-6 |
| TC-LST-019 | Unknown owner | Hand-built store with an item owned by unresolved `Alex`; `--owner Alex` | The item is returned; its marker is `owner!` | SP-LST-04, 10 | FR-OWN-05 |
| TC-LST-020 | Matches nobody | `--owner Bob` | stdout `No action items match.`; stderr `note: no action items match owner 'Bob'`; exit 0 | SP-LST-04 | FR-LST-04 |
| TC-LST-021 | Known person, no items | Roster person with no items; also an owner filter combined with `--status overdue` that matches nothing while the owner has done items | First: note on stderr, empty, exit 0. Second: **no** note (the owner alone matches items), empty, exit 0 | SP-LST-04, 07 | FR-LST-04 |
| TC-LST-022 | Assigned owner is used | Item assigned to Sam Okafor via `done` module's `assign` | `--owner "Sam Okafor"` includes it; `--owner Priya` no longer does | SP-LST-04 | FR-OWN-08 |

## C. `--status`

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-LST-030 | Done | `--status done` | 13 items; all `done` | SP-LST-05 | FR-LST-05 |
| TC-LST-031 | Overdue | `--status overdue` | Includes `Rahul Mehta: fix the pagination bug` (due 2026-09-23); excludes every done item and every item without a due date | SP-LST-05 | FR-LST-05, FR-DAT-04, AC-60 |
| TC-LST-032 | Open excludes overdue | `--status open` | Contains only not-done items due on/after 2026-10-15 or with no due date; contains no item from TC-LST-031 | SP-LST-05 | D-9 |
| TC-LST-033 | Mutually exclusive | Run `done`, `overdue`, `open` | Counts add up to 96 with no item in two result sets | SP-LST-05 | D-9, §7.4 |
| TC-LST-034 | Invalid value | `--status pending`; `--status Open`; `--status ""` | exit 2; message lists `open, done or overdue` | SP-LST-05 | FR-LST-05, AC-62 |
| TC-LST-035 | Due-today boundary | Pagination item (due 2026-09-23): `--today 2026-09-23`; then `--today 2026-09-24` | `open` on 09-23; `overdue` on 09-24 | SP-LST-05 | §7.4 |
| TC-LST-036 | Done and no-due never overdue | Done item with due date in the past; open item without due date | Statuses `done` and `open` respectively, at any `--today` | SP-LST-05 | FR-DAT-04 |

## D. `--due-before`

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-LST-040 | Strictly before | `--due-before 2026-09-10` | Items with due < 2026-09-10; an item due exactly 2026-09-10 (`Karan: export last quarter invoices`) is excluded | SP-LST-06 | FR-LST-06 |
| TC-LST-041 | No due excluded | Same | No item without a resolved due date appears (including `date?` items) | SP-LST-06 | FR-LST-06 |
| TC-LST-042 | Keywords | `--due-before today`; `--due-before tomorrow` | Dates compared against 2026-10-15 and 2026-10-16 respectively | SP-LST-06 | FR-LST-06 |
| TC-LST-043 | Invalid dates | `--due-before 2026-13-01`; `2026-02-30`; `next week`; `2026-9-5`; `""` | exit 2 each; message names the value | SP-LST-06 | FR-LST-06, AC-62 |
| TC-LST-044 | Done items included | `--due-before 2026-09-10` | Contains done items with an earlier due date, e.g. `Rahul Mehta: set up the staging environment` (done, due 2026-09-08) | SP-LST-06 | FR-LST-06 |
| TC-LST-045 | Missing value | `--due-before` | exit 2 | SP-LST-06 | FR-CLI-03 |

## E. Combining filters and empty results

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-LST-050 | AND semantics | `--owner "Rahul Mehta" --status overdue --due-before 2026-09-10` | Only Rahul Mehta's overdue items due before 2026-09-10: `open the repo access request` (09-03) and `finish login screen` (09-09) | SP-LST-07 | FR-LST-07 |
| TC-LST-051 | Empty result | `--status overdue --owner unassigned` with nothing overdue-and-unassigned | stdout exactly `No action items match.`; exit 0 | SP-LST-07 | FR-LST-08 |
| TC-LST-052 | Empty JSON | Same with `--json` | stdout is exactly `[]`; exit 0 | SP-LST-07, 12 | FR-LST-08, FR-LST-09 |

## F. Sorting

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-LST-060 | Rank order | Full list at 2026-10-15 | Rows are grouped: all overdue items first, then items with a due date (open or done, upcoming and past-done), then items without a due date | SP-LST-08 | FR-LST-03 |
| TC-LST-061 | Due then ID | Two overdue items with the same due date | The lower ID is first (e.g. `Anita: share first wireframes` and `Rahul Mehta: open the repo access request`, both due 2026-09-03; the first row of the full list is the former) | SP-LST-08 | FR-LST-03 |
| TC-LST-062 | No-due items last | Full list | Items without a due date are the final block, ordered by ID | SP-LST-08 | FR-LST-03 |
| TC-LST-063 | Done items by due date | Hand-built store: done item due 2026-12-01, open item due 2026-11-01 (Today 2026-10-15) | Open (rank 1, earlier due) before done (rank 1, later due) | SP-LST-08 | FR-LST-03 |

## G. Table content

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-LST-070 | Column order | `list` | Header is `ID  Status  Owner  Task  Due  Source  Flags` with two-space separators | SP-LST-09 | FR-LST-02 |
| TC-LST-071 | Owner display | Rows for a co-owned, an ambiguous, a group and an unassigned item | `Anita Desai & Rahul Mehta`; `Rahul Mehta / Rahul Verma`; `Everyone`; `(unassigned)` | SP-LST-09 | FR-LST-02 |
| TC-LST-072 | Due display | Item without a due date | `-` in the Due column | SP-LST-09 | FR-LST-02 |
| TC-LST-073 | Source is the latest occurrence | `Priya Nair: send the revised quote to Acme` (occurrences 09-01, 09-08, 09-15) | Source `2026-09-15 2026-09-15-quote-portal-weekly.md`; an item from `untitled.md` shows `unknown untitled.md` (CL-06) | SP-LST-09 | FR-LST-02 |
| TC-LST-074 | Flag markers | Corpus rows | `Rahul … architecture overview` → `owner?`; `Meera: chase Orbit Labs` (meeting date inferred) → `date~`; `Sam: snapshot the production DB` (`before cutover`) → `date?`; `untitled.md` `Priya … send the slides` (unknown meeting date, ambiguous owner) → `owner? date?`; `Sam: propose the on-call rotation` (`mid-October`) → `date~` | SP-LST-10 | FR-LST-02, FR-DAT-03 |
| TC-LST-075 | Roster-inferred not shown | `09-23` item `Sam: rotate the staging credentials` | Flags column empty (JSON still lists `owner_inferred_from_roster`) | SP-LST-10 | FR-OWN-03 |
| TC-LST-076 | Truncation, non-TTY | Pipe output (non-TTY); item with a 200-character task | Every table line ≤ 80 characters; the Task ends with `…`; other columns intact | SP-LST-11 | FR-LST-10 |
| TC-LST-077 | `--wide` | Same item with `--wide` | Full task text, no `…` | SP-LST-11 | FR-LST-10 |
| TC-LST-078 | Terminal width | Injected width 120 | Task column uses the extra width; no line > 120 | SP-LST-11 | FR-LST-10 |
| TC-LST-079 | Character-safe cut | Task text with multi-byte characters (e.g. `—`, `é`) at the cut point | The result is valid UTF-8 and ends with `…` | SP-LST-11 | FR-LST-10 |

## H. JSON

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-LST-080 | Shape | `list --json` | stdout is one valid JSON array of 96 objects; members exactly as SP-LST-12, in that order | SP-LST-12 | FR-LST-09 |
| TC-LST-081 | Occurrences included | The `send the revised quote` item | `occurrences` has 3 entries with `file`, `line`, `raw`, `checked`, `meeting.date` 2026-09-01 / 09-08 / 09-15 | SP-LST-12 | FR-LST-09, FR-EXT-25 |
| TC-LST-082 | Status follows Today | `--today 2026-09-20` vs `--today 2026-10-15` | `status` of the pagination item: `open` vs `overdue`; `state` is `open` in both | SP-LST-12 | §7.4 |
| TC-LST-083 | Same order as table | Compare IDs from `--json` and the table | Identical order | SP-LST-08, 12 | FR-LST-03 |
| TC-LST-084 | Conventions | Item without due date | snake_case keys; `due.date` is `null`; dates as `YYYY-MM-DD`; flags use full names (`owner_ambiguous`) | SP-LST-12 | FR-CLI-05 |

## I. Non-functional

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-LST-090 | Performance | Generated store with 10,000 items; `list` and `list --owner Priya --status overdue` | Each completes in under 1 s | SP-LST-14 | NFR-03 |
| TC-LST-091 | Determinism | Run the same `list` twice, and with `--json` | Byte-identical output | SP-LST-14 | NFR-04 |
| TC-LST-092 | Invalid Today | `list --today 15-10-2026` | exit 2; message names `--today` | SP-LST-13 | FR-CLI-03 |

---

## Coverage

| Spec item | Test cases |
|---|---|
| SP-LST-01 | TC-LST-005 |
| SP-LST-02 | TC-LST-003, 006 |
| SP-LST-03 | TC-LST-001, 002 |
| SP-LST-04 | TC-LST-010..022 |
| SP-LST-05 | TC-LST-030..036 |
| SP-LST-06 | TC-LST-040..045 |
| SP-LST-07 | TC-LST-021, 050..052 |
| SP-LST-08 | TC-LST-060..063, 083 |
| SP-LST-09 | TC-LST-001, 070..073 |
| SP-LST-10 | TC-LST-002, 019, 074, 075 |
| SP-LST-11 | TC-LST-076..079 |
| SP-LST-12 | TC-LST-052, 080..084 |
| SP-LST-13 | TC-LST-004, 092 |
| SP-LST-14 | TC-LST-090, 091 |

### Acceptance criteria assigned to this module
AC-60 → TC-LST-031 · AC-61 → TC-LST-011, 012 · AC-62 → TC-LST-034, 043 (the `--status pending` and `--due-before 2026-13-01` cases).
