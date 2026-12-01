# done: Specification

| | |
|---|---|
| **Module** | `done` (features: `actiontrack done <id>…` and `actiontrack assign <id> <name>`) |
| **Status** | Draft for review |
| **Source** | [requirement.md](../../requirement.md) v1.0 (approved) |
| **Depends on** | [core](../core/spec.md) only |
| **Related** | [plan.md](plan.md) · [testcases.md](testcases.md) · [specs/README.md](../README.md) |

## 1. Purpose

`done` owns the **manual overrides** a person applies to stored items: marking items completed, and resolving an item's owner by hand. Both are persisted in the item (core SP-CORE-01 `overrides`) and are **sticky**: later ingests honour them (ingest SP-ING-31).

`assign` lives here because it is the same kind of operation as `done` (a small, locked, atomic update of one item) and the requirements tie them together (FR-OWN-08 "sticky … like done"). Both commands are included in v1 as agreed under CL-01 (pending confirmation). `reopen` (FR-DON-06, MAY) is **deferred** (SP-DON-12).

### 1.1 In scope
ID validation · marking items done (one or several) · idempotency · persistence under lock · manual owner assignment · messages and exit codes.

### 1.2 Out of scope
How ingest applies overrides (ingest SP-ING-31) · displaying items (`list`) · name matching primitives and roster (core SP-CORE-08..11) · reopening and un-assigning (deferred).

---

## 2. `actiontrack done`

### SP-DON-01 Syntax (FR-DON-01, FR-DON-05)
```
actiontrack done <id> [<id> ...]
```
One or more IDs. Plus the global flags (core SP-CORE-20). No other flags.

### SP-DON-02 ID validation (FR-DON-02)
- A valid ID is a decimal integer made only of digits that fits a signed 64-bit integer and is at least 1 (leading zeros allowed: `007` is 7).
- Anything else is a **usage error**: empty or missing argument list, non-numeric text (`abc`), `0`, negative or signed numbers (`-3`, `+5`), decimals (`2.5`), and numbers too large for 64 bits. Exit 2, `error: invalid ID '<text>'; IDs are positive whole numbers`.
- **All** arguments are validated before any item is touched. If any argument is invalid, the command exits 2 and **nothing is changed**.
- Repeated IDs are processed once.

### SP-DON-03 Marking an item done (FR-DON-01)
The command takes the writer lock (core SP-CORE-17), loads the store, and handles each ID in the order given, after removing repeats:

| Situation | Behaviour | Message (stdout unless an error) |
|---|---|---|
| ID not in the store | No change. Counts as **not found** | stderr `error: no action item with ID <id>. Run 'actiontrack list' to see IDs.` |
| Item is already done (effective state `done`, whether from a note checkbox or an earlier `done`) | No change (SP-DON-04) | `#<id> already done` |
| Item is not done | Set the done override: `overrides.done = {date: Today}`, `state = done`, `completion = {source: cli, date: Today}`, `updated = now` | `#<id> marked done: <description>` |
| Item is orphaned (CL-22) | Treated like any other item, plus a warning on stderr: `warning: item #<id> is orphaned (its source text no longer exists in the notes)` | as above |

- `Today` and `now` come from the injected clock (core SP-CORE-07), so `--today` controls the completion date.
- Occurrences, the duplicate key, description, due date and flags are **not** modified.
- Marking an overdue item done removes its overdue status automatically (status is derived, core SP-CORE-06).

### SP-DON-04 Idempotency (FR-DON-03)
Running `done` again for an item that is already done prints `#<id> already done`, changes nothing and exits 0. When **no** ID in a run caused a change, the store is not written at all (no new backup, no timestamp change).

An item that is done only because a note shows `[x]` is "already done" and receives **no** override (CL-22): if a later note shows it unchecked, ingest reopens it (ingest SP-ING-27, Q-3). Only an explicit `done` on a not-yet-done item creates the sticky override.

### SP-DON-05 Several IDs (FR-DON-05)
Each ID's result is reported on its own line, in the order given. A **not-found** ID does not stop the others: valid IDs are applied and saved. Exit code: 0 if every ID succeeded or was already done; otherwise 3 (CL-22).

### SP-DON-06 Persistence (NFR-STO-03, NFR-STO-06)
All changes of one invocation are written with **one** atomic save (core SP-CORE-15) made while the lock is held. On a save failure nothing is changed and the command exits 1 (store left intact). If the lock cannot be obtained within the wait defined in core SP-CORE-17, the command exits 1 with the lock message.

### SP-DON-07 Stickiness (FR-DON-04)
The done override lives in the item. During a later ingest the item remains done even if the governing occurrence is unchecked, and ingest prints the warning defined in ingest SP-ING-31. This module only records the override; the behaviour is tested from both sides (TC-DON-015 and ingest TC-ING-204).

---

## 3. `actiontrack assign`

### SP-DON-08 Syntax (FR-OWN-08)
```
actiontrack assign <id> <name>
```
`<id>` is validated as in SP-DON-02 (exactly one ID). `<name>` is all remaining arguments joined with single spaces, so `assign 5 Priya Shah` and `assign 5 "Priya Shah"` are equivalent. Missing ID or name, or an invalid ID, is a usage error (exit 2).

### SP-DON-09 Resolving the person and applying (FR-OWN-08, FR-OWN-01)
The name is resolved against the roster with core `LookupPerson` (core SP-CORE-11), after taking the writer lock and loading the store:

| `LookupPerson` result | Outcome |
|---|---|
| `person(name)` | Proceed |
| `ambiguous(candidates)` | Exit 4: `error: 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name.` No change |
| `none` | Exit 3: `error: no person matches '<name>'. Known people: <roster>.` No change |
| `group` or `unassigned` | Exit 2: `error: cannot assign an item to '<name>'; give a person's name` No change |

Then for the item with the given ID:

| Situation | Behaviour | Message |
|---|---|---|
| ID not in the store | Exit 3, same message as SP-DON-03 | |
| Item's effective owner is already exactly that single person | No change, exit 0 | `#<id> already assigned to <name>` |
| Otherwise | Set `overrides.owner = {name, date: Today}`; the item's stored owner becomes kind `person` with that single name; the owner flags `owner_ambiguous`, `owner_unknown`, `owner_inferred_from_roster` are removed; `updated = now` | `#<id> assigned to <name>: <description>` |

- Any item may be assigned, whatever its current owner kind (person, ambiguous, group, unassigned, unknown) (CL-22).
- Assigning **replaces the whole owner**, including co-owners. Collaborators, occurrences, description and due date are unchanged.
- The duplicate key does **not** change (ingest SP-ING-28). Two items are never merged by `assign` (CL-18).
- Persistence follows SP-DON-06.

### SP-DON-10 Stickiness (FR-OWN-08)
The owner override lives in the item. Later ingests keep the assigned owner and do not create a new item (ingest SP-ING-31). Listing, filtering and follow-up use the assigned owner (`list` SP-LST-04, `followup` SP-FUP-03).

### SP-DON-11 Output and exit codes (FR-CLI-04, FR-CLI-06, FR-CLI-07)
Result lines go to stdout; errors and warnings to stderr (core SP-CORE-22). Every error names the input and suggests a next step (core SP-CORE-24).

| Situation | Exit |
|---|---|
| All requested changes made or already in place | 0 |
| Invalid or missing arguments; assigning to a group/unassigned keyword | 2 |
| Unknown item ID (any, in a multi-ID run); unknown person | 3 |
| Ambiguous person name | 4 |
| Persistence or lock failure | 1 |

### SP-DON-12 Deferred (CL-01)
`actiontrack reopen <id>` (FR-DON-06, MAY) and removing an owner assignment are not specified in v1. Until `reopen` exists, a mistaken `done` cannot be undone from the CLI.

---

## 4. Traceability

| Requirement | Spec items |
|---|---|
| FR-DON-01 | SP-DON-03, SP-DON-06 |
| FR-DON-02 | SP-DON-02, SP-DON-03 |
| FR-DON-03 | SP-DON-04 |
| FR-DON-04 | SP-DON-07 (override recorded here, applied by ingest SP-ING-31) |
| FR-DON-05 | SP-DON-01, SP-DON-05 |
| FR-DON-06 | SP-DON-12 (deferred) |
| FR-OWN-08 | SP-DON-08, SP-DON-09, SP-DON-10 |
| FR-OWN-01 (owner kinds) | SP-DON-09 |
| FR-CLI-03, FR-CLI-04, FR-CLI-06, FR-CLI-07 | SP-DON-02, SP-DON-11 |
| NFR-STO-03, NFR-STO-06 | SP-DON-06 |
| FR-ING-11 (atomic) | SP-DON-06 |
| AC-53 | SP-DON-07 |
| AC-63 | SP-DON-02, SP-DON-03 |

## 5. Open clarifications affecting this module
See the [clarification log](../README.md#6-clarification-log): CL-01 (`assign` included, `reopen` deferred), CL-18 (no merging after assign), CL-22 (orphaned items, multi-ID exit code, note-done items, assign scope).
