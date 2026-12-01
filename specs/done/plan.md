# done: Implementation Plan

| | |
|---|---|
| **Module** | `done` (commands `done` and `assign`) |
| **Status** | Draft for review. **No implementation starts until the specs are approved.** |
| **Spec** | [spec.md](spec.md) |
| **Tests** | [testcases.md](testcases.md) |
| **Depends on** | [core](../core/plan.md) (model, store load/save/lock, people `LookupPerson`, clock, cli) |

## 1. Approach

Both commands share one shape: **validate arguments → lock → load → apply per-item mutation → save once → report**. The mutations are small pure functions on an item (easy unit tests); the command layer only handles validation, locking and messages. It is the smallest feature module, so it is the best first feature to implement end-to-end after `core` (it exercises lock, load, atomic save and exit codes).

It imports only `core`. Ingest reads the overrides it writes through the shared store format (core SP-CORE-01), not through a code dependency.

## 2. Package layout (planned)

```
internal/done/
  command.go     registers `done` and `assign`, wiring, exit-code mapping   (SP-DON-01, 08, 11)
  ids/           ID parsing and validation                                  (SP-DON-02)
  apply/         mark-done and assign mutations on an item                  (SP-DON-03, 04, 09)
  report/        per-ID result lines and messages                           (SP-DON-03, 05, 09)
```
`apply` imports core `model` and `people` only. `ids` has no imports.

## 3. Work breakdown

| Step | Work | Spec | Test cases |
|---|---|---|---|
| PL-DON-01 | ID parser and validation (all arguments checked first, repeats removed) | SP-DON-02 | TC-DON-004, 006, 007, 012, 013 |
| PL-DON-02 | Mark-done mutation and idempotency | SP-DON-03, 04 | TC-DON-001..003, 008, 009, 014 |
| PL-DON-03 | Multi-ID handling and exit-code rule | SP-DON-05 | TC-DON-010, 011 |
| PL-DON-04 | Lock / load / single atomic save, no-op detection | SP-DON-06 | TC-DON-016..019 |
| PL-DON-05 | Sticky-done contract with ingest | SP-DON-07 | TC-DON-015 |
| PL-DON-06 | Assign: argument handling, person resolution, exit codes | SP-DON-08, 09 | TC-DON-030..035 |
| PL-DON-07 | Assign mutation, flag clearing, idempotency | SP-DON-09 | TC-DON-030, 031, 036, 037 |
| PL-DON-08 | Sticky-assign contract; effects on list and followup | SP-DON-10 | TC-DON-038..041 |
| PL-DON-09 | Messages, streams, exit-code table | SP-DON-11 | TC-DON-004, 005, 011, 033 |

## 4. Design decisions

| ID | Decision | Rationale | Spec |
|---|---|---|---|
| DD-DON-1 | Validate every argument before taking the lock | A typo in the last ID must not leave earlier IDs half-applied | SP-DON-02 |
| DD-DON-2 | Skip the save when nothing changed | Idempotency without `.bak` churn | SP-DON-04 |
| DD-DON-3 | Overrides are separate records on the item; the stored owner/state are updated alongside | Readers (`list`, `followup`) need no knowledge of overrides; ingest can still tell manual from derived values | SP-DON-03, 09 |
| DD-DON-4 | `assign` resolves names with core `LookupPerson` rather than its own matcher | One definition of name matching across features | SP-DON-09 |
| DD-DON-5 | `done` on a note-done item records no override | Matches FR-DON-03 literally ("already done") and lets later notes remain the source of truth (CL-22) | SP-DON-04 |

## 5. Risks

| Risk | Mitigation |
|---|---|
| No `reopen` means mistakes are permanent from the CLI | Documented in SP-DON-12 and raised as CL-01; `reopen` is a small follow-up if requested |
| Partial success with several IDs confuses scripts | Per-ID result lines plus a deterministic exit-code rule (SP-DON-05, CL-22) |
| Override vs. later note state diverge silently | Ingest warns (ingest SP-ING-31); both sides are tested |

## 6. Definition of done
- All TC-DON cases pass, including the cross-module cases with `ingest`, `list` and `followup`.
- Every SP-DON item is referenced by a test (coverage in testcases).
- CL-01, CL-18, CL-22 answered or accepted as defaults.

## 7. Dependencies
- **Uses from `core`:** model, store (load, lock, atomic save), roster and `LookupPerson`, clock, error categories and exit codes, message conventions.
- **Used by:** nothing. (Ingest honours the overrides written here via the store.)
