# list: Implementation Plan

| | |
|---|---|
| **Module** | `list` |
| **Status** | Draft for review. **No implementation starts until the specs are approved.** |
| **Spec** | [spec.md](spec.md) |
| **Tests** | [testcases.md](testcases.md) |
| **Depends on** | [core](../core/plan.md) (model, status derivation, store load, people `Match`/`LookupPerson`, date argument parser, clock, cli, JSON helper) |

## 1. Approach

`list` is a thin read-only pipeline: **load → filter → sort → render**. Filtering and sorting are pure functions over items so they can be unit-tested without a store; rendering is tested against golden text. It is built after `core` and can proceed in parallel with `ingest` by using hand-built stores as fixtures (and later the real corpus store).

It imports only `core` and shares no code with other features.

## 2. Package layout (planned)

```
internal/list/
  command.go   registers `list`, flags, wiring, exit-code mapping     (SP-LST-01, 02, 13)
  filter/      owner, status, due-before, orphan handling              (SP-LST-03..07)
  order/       rank + due + ID sort                                    (SP-LST-08)
  render/      table (columns, markers, truncation) and JSON           (SP-LST-09..12)
```
Dependency rule: `filter`, `order` and `render` import core `model` (and `filter` also core `people`); they do not import each other. `command.go` composes them.

## 3. Work breakdown

| Step | Work | Spec | Test cases |
|---|---|---|---|
| PL-LST-01 | Command registration, flags, argument validation | SP-LST-01 | TC-LST-005 |
| PL-LST-02 | Store access (read-only, no lock), empty/missing store, hint | SP-LST-02 | TC-LST-003, 004, 006 |
| PL-LST-03 | Base set and `--all` | SP-LST-03 | TC-LST-001, 002 |
| PL-LST-04 | `--owner` matching rules | SP-LST-04 | TC-LST-010..021 |
| PL-LST-05 | `--status` filter on displayed status | SP-LST-05 | TC-LST-030..036 |
| PL-LST-06 | `--due-before` filter | SP-LST-06 | TC-LST-040..045 |
| PL-LST-07 | Filter combination and empty-result handling | SP-LST-07 | TC-LST-050..052 |
| PL-LST-08 | Sort | SP-LST-08 | TC-LST-060..063 |
| PL-LST-09 | Table rendering and flag markers | SP-LST-09, 10 | TC-LST-070..075 |
| PL-LST-10 | Width detection and truncation, `--wide` | SP-LST-11 | TC-LST-076..079 |
| PL-LST-11 | JSON output | SP-LST-12 | TC-LST-080..084 |
| PL-LST-12 | Error mapping, performance and determinism checks | SP-LST-13, 14 | TC-LST-090..092 |

## 4. Design decisions

| ID | Decision | Rationale | Spec |
|---|---|---|---|
| DD-LST-1 | Filters operate on the stored (effective) owner and the derived displayed status; nothing is recomputed from occurrences | Keeps `list` consistent with `followup` and independent of `ingest` internals | SP-LST-04, 05 |
| DD-LST-2 | Ambiguous items match only first-name queries | Implements AC-61 without inventing a new rule: a full name is a claim about one person | SP-LST-04 |
| DD-LST-3 | Terminal width is injected (not read inside render) | Makes truncation deterministic in tests | SP-LST-11 |
| DD-LST-4 | Table built from one row-model shared with JSON | Guarantees both outputs show the same order and values | SP-LST-08, 12 |
| DD-LST-5 | Rune-aware truncation | Descriptions can contain non-ASCII text (e.g. `—`) | SP-LST-11 |

## 5. Risks

| Risk | Mitigation |
|---|---|
| Owner-filter semantics are easy to over- or under-match (AC-61) | Table-driven tests over all owner kinds (TC-LST-010..021) and CL-20 kept open |
| Terminal-width detection differs per OS | Width injected; one thin adapter around the terminal library; non-TTY default 80 is tested everywhere |
| Overdue depends on Today and time zones | Use core clock only; tests pin `--today` (TC-LST-035) |

## 6. Definition of done
- All TC-LST cases pass; golden outputs reviewed.
- Every SP-LST item is referenced by a test (coverage in testcases).
- TC-LST-090 meets NFR-03 (10,000 items < 1 s).
- CL-06, CL-20, CL-21 answered or accepted as defaults.

## 7. Dependencies
- **Uses from `core`:** model, status derivation, store load, `Match` / `LookupPerson`, CLI date parser, clock, error categories, JSON helper, terminal-width adapter.
- **Used by:** nothing.
