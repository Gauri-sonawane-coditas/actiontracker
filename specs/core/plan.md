# core: Implementation Plan

| | |
|---|---|
| **Module** | `core` |
| **Status** | Draft for review. **No implementation starts until the specs are approved.** |
| **Spec** | [spec.md](spec.md) |
| **Tests** | [testcases.md](testcases.md) |

## 1. Approach

`core` is built first because every feature depends on it. It is built bottom-up: model and clock, then people and dates, then store and config, and finally the root command. Each step is test-first, using the cases in [testcases.md](testcases.md).

## 2. Package layout (planned)

```
internal/core/
  model/     domain types, owner kinds, flags, displayed-status derivation   (SP-CORE-01..06)
  clock/     Today resolution + injected clock                              (SP-CORE-07)
  datearg/   strict CLI date parsing                                        (SP-CORE-07a)
  people/    roster, Match primitive, keywords, LookupPerson                (SP-CORE-08..11)
  store/     location, JSON codec, load, atomic save, backup, lock, IDs     (SP-CORE-12..17)
  config/    config file, env, precedence, keys                             (SP-CORE-18..19)
  cli/       root command, global flags, error taxonomy, exit codes,
             output conventions, panic recovery, help                       (SP-CORE-20..28)
cmd/actiontrack/   main: builds the root command and registers features
```

**Dependency rules inside core:** `model` imports nothing. `clock`, `datearg` and `people` import `model` at most. `store` imports `model`. `config` imports nothing from core. `cli` may import all of them.

## 3. Work breakdown

| Step | Work | Spec | Test cases |
|---|---|---|---|
| PL-CORE-01 | Define the item, occurrence, note-record, owner and due-value types and the flag set | SP-CORE-01..05 | TC-CORE-01..03 |
| PL-CORE-02 | Displayed-status derivation | SP-CORE-06 | TC-CORE-04..08 |
| PL-CORE-03 | Today resolution and injected clock | SP-CORE-07 | TC-CORE-09..12 |
| PL-CORE-04 | Strict CLI date parser | SP-CORE-07a | TC-CORE-13..17 |
| PL-CORE-05 | Roster builder from note records | SP-CORE-08 | TC-CORE-18..19 |
| PL-CORE-06 | Match primitive, keywords, LookupPerson | SP-CORE-09..11 | TC-CORE-20..29 |
| PL-CORE-07 | Store path resolution | SP-CORE-12 | TC-CORE-30..32 |
| PL-CORE-08 | JSON codec with stable ordering and schema version | SP-CORE-13 | TC-CORE-33..34 |
| PL-CORE-09 | Load paths: missing, valid, newer schema, corrupt | SP-CORE-14 | TC-CORE-35..38 |
| PL-CORE-10 | Atomic save with backup | SP-CORE-15 | TC-CORE-39..42 |
| PL-CORE-11 | ID allocator | SP-CORE-16 | TC-CORE-43..44 |
| PL-CORE-12 | Advisory lock with bounded wait | SP-CORE-17 | TC-CORE-45..46 |
| PL-CORE-13 | Config loader and validation | SP-CORE-18..19 | TC-CORE-47..52 |
| PL-CORE-14 | Root command, global flags, help, version | SP-CORE-20, 28 | TC-CORE-53..56 |
| PL-CORE-15 | Usage-error handling, streams, exit-code mapping, message format | SP-CORE-21..24 | TC-CORE-57..62 |
| PL-CORE-16 | JSON output helper | SP-CORE-25 | TC-CORE-63 |
| PL-CORE-17 | Panic recovery and verbose plumbing | SP-CORE-26..27 | TC-CORE-64..65 |
| PL-CORE-18 | Build configuration (static, no cgo, cross-compile) and dependency review | SP-CORE-29 | TC-CORE-66..67 |
| PL-CORE-19 | Determinism audit (no map-order or clock leaks) | SP-CORE-30 | TC-CORE-68 |

## 4. Design decisions

| ID | Decision | Rationale | Spec |
|---|---|---|---|
| DD-1 | Use a JSON store, not an embedded database | NFR-STO-01 prefers JSON for transparency. The expected volume (≤ 10k items) fits in memory. A pure-Go build needs no cgo SQLite. | SP-CORE-13 |
| DD-2 | Load the whole store and rewrite it whole on each change | Simplest way to get atomic saves. Fast enough for NFR-03 volumes. | SP-CORE-15 |
| DD-3 | Lock only for writers | Readers are safe thanks to rename atomicity, and `list` stays fast. | SP-CORE-17 |
| DD-4 | Error *categories* in core, messages in features | Each feature phrases its own errors; exit codes stay consistent. | SP-CORE-23 |
| DD-5 | Features register their own subcommands | Keeps features self-contained (skill-friendly). Core never imports features. | SP-CORE-20 |
| DD-6 | Candidate libraries: cobra (CLI), gopkg.in/yaml.v3 (front matter), golang.org/x/term (terminal width) | They match the NFR-02 allowances. Final choice is confirmed at the dependency review in PL-CORE-18. | SP-CORE-29 |

## 5. Risks

| Risk | Mitigation |
|---|---|
| Directory fsync and rename semantics differ on Windows | Use replace-file semantics. Run TC-CORE-39..42 on all three OSes in CI. |
| Lock file left behind after a crash | Use an OS advisory lock (released when the process exits), not just the file's existence. |
| Schema changes later | `schema_version` is written from day one. A migration hook point is reserved but not implemented (no requirement for v1). |

## 6. Definition of done
- All TC-CORE cases pass on linux, macOS and Windows.
- Every SP-CORE item is referenced by at least one test (see [testcases.md](testcases.md) §coverage).
- Open clarifications CL-01, 03, 04, 07, 08 and 12 are either confirmed or explicitly accepted as defaults.

## 7. Dependencies on other modules
None. Downstream modules: `ingest`, `list`, `done`, `followup`.
