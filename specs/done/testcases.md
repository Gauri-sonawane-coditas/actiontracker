# done: Test Cases

| | |
|---|---|
| **Module** | `done` (commands `done` and `assign`) |
| **Spec** | [spec.md](spec.md) |
| **Fixture** | The store produced by `actiontrack ingest notes/`, with `--today 2026-10-15`. Items are named by owner and task text, not by ID. |
| **Conventions** | "Store unchanged" means byte-identical store file and no new `.bak`. |

## A. `done`: arguments

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-DON-004 | Non-numeric ID | `done abc` | exit 2; `error: invalid ID 'abc'…`; store unchanged | SP-DON-02 | FR-DON-02, AC-63 |
| TC-DON-005 | Unknown ID | `done 99999` | exit 3; message `no action item with ID 99999` plus the `list` hint; store unchanged | SP-DON-03 | FR-DON-02, AC-63 |
| TC-DON-006 | No arguments | `done` | exit 2 with usage | SP-DON-02 | FR-DON-02, FR-CLI-03 |
| TC-DON-007 | Malformed numbers | `done 0`; `done -3`; `done +5`; `done 2.5`; `done 99999999999999999999` | exit 2 each (not 3) | SP-DON-02 | FR-DON-02 |
| TC-DON-012 | One bad argument blocks all | `done <valid id> abc` | exit 2; the valid item is **not** changed | SP-DON-02 | FR-DON-05 |
| TC-DON-013 | Repeated IDs | `done <id> <id>` | Processed once: one `marked done` line | SP-DON-02 | FR-DON-05 |

## B. `done`: behaviour

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-DON-001 | Mark an open item | `done <id of Rahul Mehta: fix the pagination bug>` | stdout `#<id> marked done: fix the pagination bug`; exit 0; `list --status done` now shows it; `list --json` shows `completion.source = "cli"` and `completion.date = "2026-10-15"`; `overrides.done` set | SP-DON-03 | FR-DON-01 |
| TC-DON-002 | `--today` sets the completion date | `--today 2026-11-02 done <id>` | `completion.date = "2026-11-02"` | SP-DON-03 | FR-DON-01 |
| TC-DON-003 | Overdue becomes done | Item that is `overdue` before | `list --status overdue` no longer contains it; its Status is `done` | SP-DON-03 | FR-DON-01, §7.4 |
| TC-DON-008 | Already done by `done` | Run TC-DON-001 twice | Second run: `#<id> already done`, exit 0, store unchanged | SP-DON-04 | FR-DON-03 |
| TC-DON-009 | Already done from a note | `done <id of Priya Nair: send the revised quote>` (note `[x]`) | `#<id> already done`, exit 0, store unchanged, **no override recorded** (a later `[ ]` would reopen it) | SP-DON-04 | FR-DON-03, CL-22 |
| TC-DON-010 | Several IDs | `done <a> <b> <c>` (all open) | Three `marked done` lines in the given order; one save; exit 0 | SP-DON-05 | FR-DON-05 |
| TC-DON-011 | Several IDs, one unknown | `done <a> 99999 <b>` | `a` and `b` marked done and saved; stderr error for 99999; exit 3 | SP-DON-05, 11 | FR-DON-05 |
| TC-DON-014 | Orphaned item | Hand-built store with an orphaned item; `done <id>` | Marked done; stderr warning mentions the item is orphaned; exit 0 | SP-DON-03 | FR-DON-01, CL-22 |
| TC-DON-015 | Sticky across ingest | `done <id of Rahul Verma: review the schema mapping doc>`; then `ingest notes/` again | Item still `done`; completion source `cli`; ingest prints `item #<id> was marked done manually but … still shows it open`; not reopened (also TC-ING-204) | SP-DON-07 | FR-DON-04, AC-53 |

## C. `done`: persistence

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-DON-016 | Atomic save failure | Store directory made read-only; `done <id>` | exit 1; store unchanged; no temp file left | SP-DON-06 | NFR-STO-03, AC-66 |
| TC-DON-017 | Lock held | Another process holds the lock > 5 s; `done <id>` | exit 1 with the `store is locked…` message; store unchanged | SP-DON-06 | NFR-STO-06 |
| TC-DON-018 | No write when nothing changed | All IDs already done | Store bytes and `.bak` unchanged | SP-DON-04, 06 | NFR-STO-03 |
| TC-DON-019 | Missing store | `--store` pointing to a missing file; `done 1` | exit 3 (`no action item with ID 1`); no store file created | SP-DON-03 | FR-DON-02, NFR-STO-04 |

## D. `assign`

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-DON-030 | Resolve an ambiguous item | `assign <id of 'Rahul: review Anita's PR'> "Rahul Mehta"` | `#<id> assigned to Rahul Mehta: review Anita's PR`; `list` shows owner `Rahul Mehta` and no `owner?` marker; `list --json` shows `overrides.owner` set and flag `owner_ambiguous` removed; exit 0 | SP-DON-09 | FR-OWN-08 |
| TC-DON-031 | Assign an unassigned item | `assign <id of 'Someone: update the CRM notes'> "Lena Fischer"` | Owner becomes Lena Fischer; the item appears under `list --owner "Lena Fischer"` | SP-DON-09 | FR-OWN-08 |
| TC-DON-032 | Name forms | `assign <id> Karan` (unique first name); `assign <id> Priya`; `assign <id> Bob` | First: resolves to Karan Joshi, exit 0. Second: exit 4, message lists `Priya Nair, Priya Shah`, no change. Third: exit 3, message lists known people, no change | SP-DON-09 | FR-OWN-08, FR-CLI-06 |
| TC-DON-033 | Keywords rejected | `assign <id> Everyone`; `assign <id> TBD`; `assign <id> unassigned` | exit 2 each; no change | SP-DON-09 | FR-OWN-08 |
| TC-DON-034 | Unknown item | `assign 99999 "Sam Okafor"` | exit 3; message `no action item with ID 99999`; no change | SP-DON-09 | FR-DON-02 |
| TC-DON-035 | Argument errors and unquoted names | `assign`; `assign 5`; `assign abc "Sam Okafor"`; `assign <id> Priya Shah` (unquoted) | First three exit 2. The unquoted name is accepted as `Priya Shah` | SP-DON-08 | FR-CLI-03 |
| TC-DON-036 | Idempotent | Run TC-DON-030 twice | Second run: `#<id> already assigned to Rahul Mehta`, exit 0, store unchanged | SP-DON-09 | FR-OWN-08 |
| TC-DON-037 | Reassign a person-owned item | `assign <id of 'Karan: refund affected customers'> "Sam Okafor"` | Owner becomes Sam Okafor (CL-22); co-owners, if any, are replaced; collaborators unchanged | SP-DON-09 | FR-OWN-08 |
| TC-DON-038 | Sticky across ingest | After TC-DON-030, `ingest notes/` again | Effective owner still Rahul Mehta; no extra item created (item count unchanged); report shows `0 new` | SP-DON-10 | FR-OWN-08, AC-53 (also TC-ING-205) |
| TC-DON-039 | Effect on `list` | After TC-DON-030 | `list --owner "Rahul Mehta"` includes it; `list --owner "Rahul Verma"` does not; `list --owner Rahul` still includes it (via person match) | SP-DON-10 | FR-LST-04 |
| TC-DON-040 | Effect on `followup` | After TC-DON-030, `followup "Rahul Mehta"` | The item appears in the main Open/Overdue sections (not in the ambiguous section, and no stderr ambiguity warning for it) | SP-DON-10 | FR-FUP-02, FR-FUP-03 |
| TC-DON-041 | Nothing else changes | Compare an item before and after `assign` | Same occurrences, description, due, key and collaborators; only `owner`, owner flags, `overrides.owner` and `updated` differ | SP-DON-09 | FR-DUP-01 |

## E. Output conventions

| ID | Scenario | Check | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-DON-050 | Streams | Run TC-DON-011 capturing stdout and stderr | Result lines on stdout; errors and warnings on stderr | SP-DON-11 | FR-CLI-04 |
| TC-DON-051 | Messages are actionable | Check each error from sections A–D | Each names the offending input and includes a next step (`list` hint, "Use the full name", known people) | SP-DON-11 | FR-CLI-07 |

---

## Coverage

| Spec item | Test cases |
|---|---|
| SP-DON-01 | TC-DON-006, 010 |
| SP-DON-02 | TC-DON-004, 006, 007, 012, 013 |
| SP-DON-03 | TC-DON-001..003, 005, 009, 014, 019 |
| SP-DON-04 | TC-DON-008, 009, 018 |
| SP-DON-05 | TC-DON-010, 011 |
| SP-DON-06 | TC-DON-016..018 |
| SP-DON-07 | TC-DON-015 |
| SP-DON-08 | TC-DON-035 |
| SP-DON-09 | TC-DON-030..037, 041 |
| SP-DON-10 | TC-DON-038..040 |
| SP-DON-11 | TC-DON-011, 050, 051 |
| SP-DON-12 | (deferred; no tests) |

### Acceptance criteria assigned to this module
AC-63 → TC-DON-004, 005 · AC-53 → TC-DON-015, 038 (with ingest TC-ING-204, 205).
