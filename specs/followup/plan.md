# followup: Implementation Plan

| | |
|---|---|
| **Module** | `followup` |
| **Status** | Draft for review. **No implementation starts until the specs are approved.** |
| **Spec** | [spec.md](spec.md) |
| **Tests** | [testcases.md](testcases.md) |
| **Depends on** | [core](../core/plan.md) (model, status derivation, store load, people `LookupPerson`, config, clock, cli, JSON helper) |

## 1. Approach

`followup` is a read-only pipeline: **resolve person → select items → render text → derive address → emit**. Everything before "emit" is pure and unit-testable (selection, ordering, rendering, address derivation). The output layer is the only part that touches stdout or a file.

The module deliberately has **no mail or network code**; the agent integration is a documentation deliverable (SP-FUP-14), not a library. It imports only `core`.

## 2. Package layout (planned)

```
internal/followup/
  command.go   registers `followup`, flags, order of checks, exit-code mapping   (SP-FUP-01, 16)
  select/      person → items, sections, ambiguous items, ordering               (SP-FUP-02..06)
  render/      item lines, subject, body                                         (SP-FUP-07..09)
  address/     override/template derivation, normalisation, validation           (SP-FUP-10)
  output/      preview, JSON payload, atomic `--out` write                       (SP-FUP-11)
docs/agent/    agent instructions for creating the Gmail draft                   (SP-FUP-14, location per CL-24)
```
Dependency rule: `select`, `render`, `address` and `output` import core only (`render` and `output` also use `select`'s result type). No package imports `net`, `net/http`, `net/smtp` or similar.

## 3. Work breakdown

| Step | Work | Spec | Test cases |
|---|---|---|---|
| PL-FUP-01 | Command registration, flags, argument validation | SP-FUP-01 | TC-FUP-007 |
| PL-FUP-02 | Owner resolution and its exit codes | SP-FUP-02 | TC-FUP-001..008 |
| PL-FUP-03 | Item selection (co-owners, orphans, collaborators, groups) | SP-FUP-03 | TC-FUP-010..014 |
| PL-FUP-04 | Sections, ordering, subject count | SP-FUP-04, 08 | TC-FUP-015..017, 021 |
| PL-FUP-05 | Ambiguous items and `--include-ambiguous` | SP-FUP-05 | TC-FUP-018, 019 |
| PL-FUP-06 | "No open items" path (before address derivation) | SP-FUP-06 | TC-FUP-030, 031 |
| PL-FUP-07 | Item-line rendering (days overdue, approx., co-owner, source, unknown date) | SP-FUP-07 | TC-FUP-022..029 |
| PL-FUP-08 | Body assembly and confidentiality guarantee | SP-FUP-09 | TC-FUP-020, 028 |
| PL-FUP-09 | Address derivation, overrides, failures | SP-FUP-10 | TC-FUP-040..047 |
| PL-FUP-10 | Output: preview, JSON, `--out`, stderr reminder | SP-FUP-11 | TC-FUP-050..054 |
| PL-FUP-11 | Read-only behaviour and determinism | SP-FUP-12, 15 | TC-FUP-055, 056 |
| PL-FUP-12 | "Never sends" checks (import audit) | SP-FUP-13 | TC-FUP-060 |
| PL-FUP-13 | Agent instructions document | SP-FUP-14 | TC-FUP-061 |
| PL-FUP-14 | Cross-module checks (assign → followup) | SP-FUP-03, 05 | TC-FUP-062 |

## 4. Design decisions

| ID | Decision | Rationale | Spec |
|---|---|---|---|
| DD-FUP-1 | The CLI renders; the agent creates the draft | Decision D-1. Keeps the binary offline, testable and incapable of sending. | SP-FUP-13, 14 |
| DD-FUP-2 | Ambiguous items are opt-in and clearly separated | A wrong guess would send someone else's tasks; FR-FUP-03 and D-8 | SP-FUP-05 |
| DD-FUP-3 | Address derivation only after items are found | A no-op follow-up must not require configuration | SP-FUP-06, 16 |
| DD-FUP-4 | Body text is a constant template in v1 | Custom templates wait for CL-08; avoids inventing a template language | SP-FUP-09 |
| DD-FUP-5 | `--out` writes via temp file + rename | A partially written payload must never be picked up by an agent | SP-FUP-11 |
| DD-FUP-6 | Payload key order and `item_ids` order fixed | Deterministic output for agents and tests | SP-FUP-11, 15 |

## 5. Risks

| Risk | Mitigation |
|---|---|
| Wrong or unreachable recipient address from the pattern | Overrides, explicit errors (exit 2/3), and a draft the human reviews before sending |
| Leaking note content (e.g. confidential findings) | Body built only from item lines; test with the security-review fixture (TC-FUP-028) |
| An agent calling a send tool | Explicit prohibition in the agent instructions (TC-FUP-061); the binary cannot send; Gmail draft only |
| Same person drafted repeatedly | Out of scope for v1 (`--record-draft` deferred); the human sees duplicates in Drafts |
| Surname rules (multi-word, diacritics) produce unexpected addresses | Rules fixed in SP-FUP-10 and tested (TC-FUP-045); CL-24 open |

## 6. Definition of done
- All TC-FUP cases pass; golden previews reviewed.
- Every SP-FUP item is referenced by a test (coverage in testcases).
- The agent instructions exist and satisfy the checklist in SP-FUP-14.
- CL-06, CL-08, CL-21, CL-23, CL-24 answered or accepted as defaults.

## 7. Dependencies
- **Uses from `core`:** model, status derivation, store load, `LookupPerson`, config (`email.*`), clock, error categories, JSON helper.
- **Used by:** nothing. (The agent instructions refer to the `followup --json` output contract.)
