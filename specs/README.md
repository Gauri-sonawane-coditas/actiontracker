# actiontrack: Module Specifications

| | |
|---|---|
| **Status** | Draft for review. **Awaiting approval; no implementation has started.** |
| **Source of truth** | [requirement.md](../requirement.md) v1.0 (approved, unchanged) |
| **Method** | Specification-Driven Development (SDD): requirements → module specs → test cases → plan → (after approval) implementation |
| **Target** | Go CLI, single binary, one process (not microservices) |

## 1. Purpose and how to read these documents

`requirement.md` says **what** actiontrack must do. These documents divide that into modules and say, for each module, **exactly how it must behave** (`spec.md`), **how it will be verified** (`testcases.md`) and **how it will be built** (`plan.md`). Every statement traces back to a requirement ID, and every spec item has at least one test case.

| Document (per module) | Answers | ID prefix |
|---|---|---|
| `spec.md` | What the module does: rules, inputs, outputs, errors, edge cases, traceability to requirements | `SP-<MOD>-nn` |
| `testcases.md` | How each rule is verified, with concrete inputs from the `notes/` corpus and expected results | `TC-<MOD>-nnn` |
| `plan.md` | Package layout, work breakdown, design decisions, risks, definition of done | `PL-<MOD>-nn`, `DD-<MOD>-n` |

Reading order for a reviewer: this README → `core/spec.md` → one feature's `spec.md` → its `testcases.md`.

## 2. Module breakdown

The application is split **by feature**: one module per CLI command, plus one shared `core`. Features depend only on `core`, never on each other.

| Module | Command | Responsibility | Spec items | Test cases | Plan steps |
|---|---|---|---|---|---|
| [core](core/spec.md) | root command | Domain model, status derivation, JSON store (atomic save, lock, IDs), people roster and name matching, CLI date arguments, configuration, global flags, exit codes, error and output conventions | 32 | 68 | 19 |
| [ingest](ingest/spec.md) | `ingest <folder>` | Folder scan, file gate, Markdown parsing, due-date and owner resolution, duplicate merging, re-ingest and orphaning, ingest report and trace | 35 | 204 | 18 |
| [list](list/spec.md) | `list` | Filters (`--owner`, `--status`, `--due-before`), sorting, table and JSON output | 14 | 57 | 12 |
| [done](done/spec.md) | `done <id>…`, `assign <id> <name>` | Manual overrides: mark done, assign owner; both sticky | 12 | 33 | 9 |
| [followup](followup/spec.md) | `followup <owner>` | Owner-specific draft payload (subject, body, recipient), ambiguity handling, agent instructions for Gmail `create_draft` | 16 | 49 | 14 |
| | | **Total** | **109** | **411** | **72** |

Files: `specs/<module>/{spec,plan,testcases}.md` for each of the five modules (15 files), plus this README.

### Why these boundaries
- **One module per command** keeps each feature self-contained; a feature folder can later become a skill without touching the others.
- **`core` holds only what at least two features need** (model, store, people, date arguments, config, CLI shell). Anything used by one feature stays in that feature: Markdown parsing, relative-date resolution and duplicate merging live in `ingest`; filtering and rendering live in `list`; email building lives in `followup`.
- **`assign` is in `done`** because it is the same kind of operation (a locked, atomic, sticky override on one item) and FR-OWN-08 ties it to `done`.
- **No separate modules** for dates, parser, config or reporting: each has exactly one consumer.

## 3. Dependencies

```
   ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌────────────┐
   │  ingest  │  │   list   │  │   done   │  │  followup  │   ← features, one per command
   └────┬─────┘  └────┬─────┘  └────┬─────┘  └─────┬──────┘
        └─────────────┴──────┬──────┴──────────────┘
                             ▼
                       ┌──────────┐
                       │   core   │   ← shared foundation
                       └──────────┘
```

**Rules**
1. A feature module may import `core`; it must **not** import another feature.
2. `core` must not import any feature. Features register their subcommands with the root command (core SP-CORE-20).
3. Features communicate **only through the store file** (the contract is core SP-CORE-01..05 and SP-CORE-13): `ingest` writes items and occurrences; `done` writes overrides that `ingest` honours; `list` and `followup` read.
4. No module (and so no binary) has network or mail code (core SP-CORE-29, FR-EML-01).
5. Inside each module the layering is in its `plan.md` §2.

**Cross-module contracts to keep in mind**

| Contract | Defined in | Used by |
|---|---|---|
| Item, occurrence, owner kinds, flags, `overrides` | core SP-CORE-01..05 | all |
| Displayed status (open / overdue / done) | core SP-CORE-06 | list, followup, done |
| Roster, `Match`, `LookupPerson` | core SP-CORE-08..11 | ingest, list, done, followup |
| Latest-wins and "governing occurrence" | ingest SP-ING-27 | list (Source column), followup (item line) |
| Sticky overrides | done SP-DON-07, SP-DON-10 | ingest SP-ING-31 |

## 4. Conventions

| Item | Convention |
|---|---|
| IDs | `SP-` spec item · `TC-` test case · `PL-` plan step · `DD-` design decision · `CL-` clarification · `DR-` date-resolution rule (ingest SP-ING-24) |
| Requirement keywords | MUST / SHOULD / MAY as in `requirement.md` (RFC 2119) |
| Optional requirements | **SHOULD items are specified** (`assign`, multi-ID `done`, `ingest --json`); **MAY items are deferred** and listed in each module (`reopen`, `--strict`, `--record-draft`, `--suggest-duplicates`, parent item ID) (CL-01) |
| Fixture | The `notes/` corpus, Today = `2026-10-15` for tests. Corpus totals (119 occurrences → 96 items, 33 of 35 `.md` files ingested) were derived by analysis and are to be confirmed when the golden file is first generated |
| No code | These documents describe behaviour in prose and tables. They contain no Go source |

## 5. Traceability

### 5.1 Requirement → module → spec → tests

Spec and test IDs are in the module named in the second column. `core` tests are `TC-CORE-nn`, `ingest` `TC-ING-nnn`, and so on.

**CLI (§4.1)**

| Requirement | Module | Spec | Tests |
|---|---|---|---|
| FR-CLI-01 | core | SP-CORE-20 | TC-CORE-53, 54 |
| FR-CLI-02 | core | SP-CORE-07, 12, 18, 20 | TC-CORE-09..11, 30, 31, 47, 55 |
| FR-CLI-03 | core (+ each feature's arguments) | SP-CORE-21; SP-ING-01; SP-LST-01; SP-DON-02, 08; SP-FUP-01 | TC-CORE-12, 49, 57..59; TC-ING-006; TC-LST-005; TC-DON-004, 006, 035; TC-FUP-007 |
| FR-CLI-04 | core | SP-CORE-22 | TC-CORE-60; TC-ING-217; TC-DON-050 |
| FR-CLI-05 | core, ingest, list, followup | SP-CORE-25; SP-ING-32; SP-LST-12; SP-FUP-11 | TC-CORE-63; TC-ING-219; TC-LST-080..084; TC-FUP-051 |
| FR-CLI-06 | core | SP-CORE-23; SP-DON-11; SP-FUP-16 | TC-CORE-61; TC-ING-220; TC-FUP-003..006 |
| FR-CLI-07 | core | SP-CORE-24; SP-DON-11 | TC-CORE-62; TC-DON-051; TC-LST-003 |

**Ingest (§4.2) and extraction (§5)**

| Requirement | Module | Spec | Tests |
|---|---|---|---|
| FR-ING-01 | ingest | SP-ING-03 | TC-ING-005, 007..012 |
| FR-ING-02 | ingest | SP-ING-02 | TC-ING-001..005 |
| FR-ING-03 | ingest | SP-ING-03 | TC-ING-010 |
| FR-ING-04 | ingest | SP-ING-04, 05 | TC-ING-013..021 |
| FR-ING-05 | ingest | SP-ING-04 | TC-ING-013..018 |
| FR-ING-06 | ingest | SP-ING-09..12 | TC-ING-029, 030, 033, 034, 059 |
| FR-ING-07 | ingest | SP-ING-13 | TC-ING-035, 058 |
| FR-ING-08 | ingest | SP-ING-07..28 | all parsing, date, owner and merge tests |
| FR-ING-09 | ingest | SP-ING-30 | TC-ING-195, 210 |
| FR-ING-10 | ingest | SP-ING-30 | TC-ING-197..203 |
| FR-ING-11 | ingest, core | SP-ING-06; SP-CORE-15 | TC-ING-207, 208; TC-CORE-39..42 |
| FR-ING-12 | ingest | SP-ING-32 | TC-ING-215..219 |
| FR-ING-13 | ingest | SP-ING-05, 32 | TC-ING-019, 220 |
| FR-EXT-01 | ingest | SP-ING-07 | TC-ING-039, 040 |
| FR-EXT-02 | ingest | SP-ING-08 | TC-ING-023, 024, 036, 037 |
| FR-EXT-10 | ingest | SP-ING-09 | TC-ING-022, 033 |
| FR-EXT-11 | ingest | SP-ING-10 | TC-ING-022, 025..028, 032, 038 |
| FR-EXT-12 | ingest | SP-ING-11 | TC-ING-029, 030, 032 |
| FR-EXT-13 | ingest | SP-ING-11 | TC-ING-031 |
| FR-EXT-14 | ingest | SP-ING-12 | TC-ING-022, 034 |
| FR-EXT-15 | core, ingest | SP-CORE-08; SP-ING-25 | TC-CORE-18, 19; TC-ING-035, 154 |
| FR-EXT-20 | ingest | SP-ING-15, 16, 17 | TC-ING-041..051, 059, 060 |
| FR-EXT-21 | ingest | SP-ING-18 | TC-ING-046 |
| FR-EXT-22 | ingest | SP-ING-18 | TC-ING-045 |
| FR-EXT-23 | ingest | SP-ING-14 | TC-ING-024, 052..057 |
| FR-EXT-24 | ingest | SP-ING-15 | TC-ING-041, 042 |
| FR-EXT-25 | core, ingest | SP-CORE-02; SP-ING-20 | TC-CORE-02; TC-ING-044, 047, 048; TC-LST-081 |
| FR-EXT-26 | ingest | SP-ING-19 | TC-ING-051, 082 |
| FR-EXT-30 | ingest | SP-ING-21 | TC-ING-061..068, 081 |
| FR-EXT-31 | ingest | SP-ING-22 | TC-ING-069..080 |
| FR-EXT-32 | ingest | SP-ING-22 | TC-ING-070..072, 134 |
| FR-EXT-33 | ingest | SP-ING-23 | TC-ING-061..069, 073, 074, 077 |

**Dates, owners, duplicates, IDs (§6, §7)**

| Requirement | Module | Spec | Tests |
|---|---|---|---|
| FR-DAT-01 | ingest | SP-ING-24 | TC-ING-090..136 |
| FR-DAT-02 | ingest | SP-ING-24, 27 | TC-ING-115, 125, 132, 188 |
| FR-DAT-03 | ingest, list, followup | SP-ING-24; SP-LST-10; SP-FUP-07 | TC-ING-096, 106, 109, 123, 124; TC-LST-074; TC-FUP-023, 024 |
| FR-DAT-04 | core, list | SP-CORE-06; SP-LST-05 | TC-CORE-07; TC-LST-031, 036 |
| FR-OWN-01 | core, ingest | SP-CORE-03, 10; SP-ING-25 | TC-CORE-01, 26; TC-ING-146, 149, 150 |
| FR-OWN-02 | core, ingest | SP-CORE-09; SP-ING-25 | TC-CORE-20, 21, 23; TC-ING-140, 141, 143, 144 |
| FR-OWN-03 | ingest | SP-ING-25 | TC-ING-143; TC-LST-075 |
| FR-OWN-04 | ingest | SP-ING-25 | TC-CORE-22; TC-ING-142, 152 |
| FR-OWN-05 | core, ingest | SP-CORE-03; SP-ING-25 | TC-CORE-25; TC-ING-151; TC-LST-019; TC-FUP-008 |
| FR-OWN-06 | core | SP-CORE-09 | TC-CORE-19, 24; TC-ING-145 |
| FR-OWN-07 | ingest, list, followup | SP-ING-25; SP-LST-04; SP-FUP-03 | TC-ING-064, 147, 148; TC-LST-016; TC-FUP-012 |
| FR-OWN-08 | done | SP-DON-08..10 | TC-DON-030..041; TC-ING-205 |
| FR-DUP-01 | ingest | SP-ING-28 | TC-ING-181, 182 |
| FR-DUP-02 | ingest | SP-ING-26 | TC-ING-160..178, 183 |
| FR-DUP-03 | ingest | SP-ING-27 | TC-ING-160..177, 187..189 |
| FR-DUP-04 | ingest | SP-ING-27 | TC-ING-184..186 |
| FR-DUP-05 | ingest | SP-ING-28 | TC-ING-179 |
| FR-DUP-06 | ingest | SP-ING-25, 26, 29 | TC-ING-153, 190 |
| FR-ID-01 | core, ingest | SP-CORE-16; SP-ING-26, 29 | TC-CORE-43, 44; TC-ING-191, 196 |

**List, done, follow-up (§4.3–4.5, §8)**

| Requirement | Module | Spec | Tests |
|---|---|---|---|
| FR-LST-01 | list | SP-LST-03 | TC-LST-001, 002 |
| FR-LST-02 | list | SP-LST-09, 10 | TC-LST-070..075 |
| FR-LST-03 | list | SP-LST-08 | TC-LST-060..063 |
| FR-LST-04 | list | SP-LST-04 | TC-LST-010..022 |
| FR-LST-05 | list | SP-LST-05 | TC-LST-030..036 |
| FR-LST-06 | list, core | SP-LST-06; SP-CORE-07a | TC-LST-040..045; TC-CORE-13..17 |
| FR-LST-07 | list | SP-LST-07 | TC-LST-050 |
| FR-LST-08 | list | SP-LST-07 | TC-LST-051 |
| FR-LST-09 | list | SP-LST-12 | TC-LST-052, 080..084 |
| FR-LST-10 | list | SP-LST-11 | TC-LST-076..079 |
| FR-DON-01 | done | SP-DON-03, 06 | TC-DON-001..003 |
| FR-DON-02 | done | SP-DON-02, 03 | TC-DON-004..007, 019 |
| FR-DON-03 | done | SP-DON-04 | TC-DON-008, 009, 018 |
| FR-DON-04 | done, ingest | SP-DON-07; SP-ING-31 | TC-DON-015; TC-ING-204 |
| FR-DON-05 | done | SP-DON-01, 05 | TC-DON-010..013 |
| FR-DON-06 | done | SP-DON-12 (deferred, CL-01) | none |
| FR-FUP-01 | followup | SP-FUP-02 | TC-FUP-001..008 |
| FR-FUP-02 | followup | SP-FUP-03, 04 | TC-FUP-010..017 |
| FR-FUP-03 | followup | SP-FUP-05 | TC-FUP-018, 019 |
| FR-FUP-04 | followup | SP-FUP-06 | TC-FUP-030, 031 |
| FR-FUP-05 | followup | SP-FUP-07 | TC-FUP-020..027 |
| FR-FUP-06 | followup | SP-FUP-09 | TC-FUP-028 |
| FR-FUP-07 | followup | SP-FUP-11 | TC-FUP-050..054 |
| FR-FUP-08 | followup | SP-FUP-13 | TC-FUP-060 |
| FR-EML-01 | followup, core | SP-FUP-12, 13; SP-CORE-29 | TC-FUP-055, 060; TC-CORE-67 |
| FR-EML-02 | followup | SP-FUP-14 | TC-FUP-061 |
| FR-EML-03 | followup | SP-FUP-14 (recording deferred, CL-01) | TC-FUP-061 |
| FR-EML-10 | followup | SP-FUP-10 | TC-FUP-040, 041, 044, 045 |
| FR-EML-11 | followup | SP-FUP-10 | TC-FUP-043 |
| FR-EML-12 | followup | SP-FUP-10 | TC-FUP-042, 047 |
| FR-EML-13 | followup | SP-FUP-10 | TC-FUP-046 |
| FR-EML-20 | followup | SP-FUP-08 | TC-FUP-020, 021 |
| FR-EML-21 | followup | SP-FUP-09 (template pending CL-08) | TC-FUP-020 |
| FR-EML-22 | followup | SP-FUP-15 | TC-FUP-056 |

**Persistence and non-functional (§9, §10)**

| Requirement | Module | Spec | Tests |
|---|---|---|---|
| NFR-STO-01 | core | SP-CORE-12, 13 | TC-CORE-30..34 |
| NFR-STO-02 | core | SP-CORE-13, 14 | TC-CORE-33, 36 |
| NFR-STO-03 | core | SP-CORE-15 | TC-CORE-39..42 |
| NFR-STO-04 | core | SP-CORE-14, 15 | TC-CORE-35, 39 |
| NFR-STO-05 | core | SP-CORE-14, 15 | TC-CORE-37, 38, 40 |
| NFR-STO-06 | core | SP-CORE-17 | TC-CORE-45, 46 |
| NFR-STO-07 | core | SP-CORE-01, 02, 02a | TC-CORE-02 |
| NFR-01 | core | SP-CORE-29 | TC-CORE-66 |
| NFR-02 | core | SP-CORE-29 | TC-CORE-67 |
| NFR-03 | ingest, list | SP-ING-34; SP-LST-14 | TC-ING-225; TC-LST-090 |
| NFR-04 | core, all | SP-CORE-30 and each module's determinism item | TC-CORE-34, 68; TC-ING-228; TC-LST-091; TC-FUP-056 |
| NFR-05 | core, ingest | SP-CORE-26; SP-ING-05, 34 | TC-CORE-64, 65; TC-ING-020, 227 |
| NFR-06 | all | Realised by the test suites themselves: the corpus golden file (TC-ING-178, 215, 216) and the module test cases | every `testcases.md` |
| NFR-07 | followup | SP-FUP-09 | TC-FUP-028 |
| NFR-08 | core | SP-CORE-28 | TC-CORE-56 |
| NFR-09 | ingest, core | SP-ING-33; SP-CORE-27 | TC-ING-221, 222 |

**Goals, decisions and open questions from requirement.md**

| Item | Where it lands |
|---|---|
| G1 nothing silently lost | SP-ING-04, 05, 19; TC-ING-019, 059, 082 |
| G2 duplicates tracked once | SP-ING-26..28; TC-ING-160..178 |
| G3 relative dates visible | SP-ING-24; SP-LST-10; SP-FUP-07 |
| G4 owners correct or reported | SP-ING-25; SP-FUP-05 |
| G5 malformed files never abort | SP-ING-05; TC-ING-019, 020, 227 |
| G6 never send | SP-FUP-13, 14; TC-FUP-060, 061 |
| D-1 | SP-FUP-13, 14 · D-2 SP-FUP-10 · D-3 SP-ING-27 · D-4 SP-ING-24 · D-5 SP-CORE-29 · D-6 SP-ING-25, SP-FUP-03 · D-7 SP-ING-09..12 · D-8 SP-ING-25, SP-FUP-05 · D-9 SP-CORE-06, SP-LST-05 · D-10 SP-ING-22 · D-11 SP-ING-11 |
| Q-1 (`by Friday` on a Friday) | SP-ING-24 DR-06; TC-ING-113 |
| Q-2 (collaborator items) | SP-LST-04, SP-FUP-03; TC-LST-016, TC-FUP-012 |
| Q-3 (later `[ ]` reopens) | SP-ING-27; TC-ING-184 |
| Q-4 (deleted files) | SP-ING-30; TC-ING-202 |
| Q-5 (recursion) | SP-ING-03, 35; TC-ING-009 |
| Q-6 (`followup --all`) | deferred (SP-FUP-07 section "Deferred") |

### 5.2 Acceptance criteria → module and tests

| AC | Module | Tests |
|---|---|---|
| AC-01 | ingest | TC-ING-007 |
| AC-02 | ingest | TC-ING-013, 015, 019 |
| AC-03 | ingest | TC-ING-030, 033, 059 |
| AC-04 | ingest | TC-ING-039 |
| AC-05 | ingest | TC-ING-195 |
| AC-10 | ingest | TC-ING-025, 026 |
| AC-11 | ingest | TC-ING-023 |
| AC-12 | ingest | TC-ING-029, 123 |
| AC-13 | ingest | TC-ING-034, 143 |
| AC-20 | ingest | TC-ING-052 |
| AC-21 | ingest | TC-ING-053, 054 |
| AC-22 | ingest | TC-ING-044, 045, 047, 048 |
| AC-23 | ingest | TC-ING-042 |
| AC-30 | ingest | TC-ING-140 |
| AC-31 | ingest | TC-ING-141 |
| AC-32 | ingest | TC-ING-142 |
| AC-33 | ingest | TC-ING-145..147 |
| AC-34 | ingest | TC-ING-149, 150 |
| AC-40 | ingest | TC-ING-090, 091, 111 |
| AC-41 | ingest | TC-ING-101, 108, 110 |
| AC-42 | ingest | TC-ING-094, 098, 103, 105 |
| AC-43 | ingest | TC-ING-096, 100 |
| AC-44 | ingest | TC-ING-106, 109 |
| AC-45 | ingest | TC-ING-069, 130 |
| AC-46 | ingest | TC-ING-074, 075, 125, 132 |
| AC-47 | ingest | TC-ING-070..072, 134 |
| AC-48 | ingest | TC-ING-078, 114 |
| AC-50 | ingest | TC-ING-160..178 |
| AC-51 | ingest | TC-ING-179 |
| AC-52 | ingest | TC-ING-180 |
| AC-53 | ingest, done | TC-ING-204; TC-DON-015, 038 |
| AC-60 | list | TC-LST-031 |
| AC-61 | list | TC-LST-011, 012 |
| AC-62 | list, core | TC-LST-034, 043; TC-CORE-14 |
| AC-63 | done | TC-DON-004, 005 |
| AC-64 | followup | TC-FUP-003, 004, 010, 020 |
| AC-65 | followup | TC-FUP-005, 007 |
| AC-66 | core, ingest, done | TC-CORE-41; TC-ING-207; TC-DON-016 |

All 41 acceptance criteria of `requirement.md` §11 are covered.

## 6. Clarification log

Anything the approved requirements do not settle is recorded here instead of being assumed. For each item the specs use the **proposed default** so the documents stay testable, and mark it *pending*. **None of these is silently decided:** each can be overridden by your answer, which changes only the places listed.

**"Blocks implementation"** = the affected module should not be implemented until the question is answered or the default is explicitly accepted.

| ID | Question | Proposed default (used in the specs) | Affects | Blocks implementation? |
|---|---|---|---|---|
| CL-01 | Which optional requirements are in v1? | SHOULD items in (`assign`, multi-ID `done`, `ingest --json`); MAY items deferred (`reopen`, `--strict`, `--record-draft`, `--suggest-duplicates`, parent item ID) | done, ingest, followup, core | **Yes** |
| CL-02 | FR-DUP-06 (order-independent result) vs FR-ID-01 (IDs assigned on creation) | Item **content** is order-independent; IDs are stable once assigned; within one run new IDs follow (meeting date, file, line) | ingest SP-ING-29 | **Yes** |
| CL-03 | Config file format and default path | JSON, `$XDG_CONFIG_HOME/actiontrack/config.json` (OS equivalents), keys listed in core SP-CORE-19 | core SP-CORE-18, 19 | No |
| CL-04 | How long a second writer waits for the store lock (NFR-STO-06 says "briefly") | 5 seconds, then exit 1 | core SP-CORE-17 | No |
| CL-05 | "Near the top" of a note for the `Date:` / `Attendees:` lines (FR-EXT-11, 14) | Within the first 20 lines after any front matter | ingest SP-ING-10, 12 | No |
| CL-06 | Which meeting is shown as an item's source when it has several occurrences | The latest occurrence (the governing occurrence) | list SP-LST-09; followup SP-FUP-07 | No |
| CL-07 | Time zone used for "Today" | System local time zone | core SP-CORE-07 | No |
| CL-08 | Format of the configurable email body template (FR-EML-21 "SHOULD be configurable") | Not specified. v1 uses the built-in body; `email.body_template` is reserved | core SP-CORE-19; followup SP-FUP-09 | Only the template feature |
| CL-09 | Meaning of a table's `Status` and `Due` cells (FR-EXT-20c does not define them) | `Due` read as a bare date expression, unrecognised text → unresolved; `Status` of `done`, `x`, `[x]`, `complete(d)` = checked, everything else open | ingest SP-ING-17 | No |
| CL-10 | Which occurrence supplies an item's description and collaborators (FR-DUP-03/04 cover only due date and status) | The latest occurrence | ingest SP-ING-27 | No |
| CL-11 | Definitions of the ingest summary counts ("merged", "inferred or unresolved date") (FR-ING-12) | As defined in ingest SP-ING-32 | ingest SP-ING-32 | No |
| CL-12 | Timestamps written when `--today` overrides the date | That date at 00:00 local time, so output is reproducible | core SP-CORE-07 | No |
| CL-13 | Parser micro-rules not in the requirements: symlinks to files are followed; empty checklist items ignored with a warning; owner names must start with an upper-case letter, 1–3 words; `@handle` accepted with `:` or ` to `; a date expression must match completely (`Friday afternoon` does not); an optional year is accepted in due dates (`16 Sep 2026`); `Sept` and common weekday abbreviations accepted | As described | ingest SP-ING-03, 15, 21, 24 | No |
| CL-14 | Identity of `unknown` owners in the duplicate key (FR-DUP-01 lists only person, ambiguous, group, unassigned) | `unknown:` + lower-cased name as written | ingest SP-ING-28 | No |
| CL-15 | How event-relative deadlines are recognised (§3.7 names `before cutover`, `before the next review` as unresolvable) | A `before …` phrase that is not a date expression, when no dated marker exists, is stored as unresolved | ingest SP-ING-22 | No |
| CL-16 | Year-less dates (`10 Sep`) when the meeting date is unknown (§7.1 mentions only "relative expressions") | Treated as D-dependent: unresolved | ingest SP-ING-24 DR-16 | No |
| CL-17 | Co-owner lists containing an ambiguous or unknown name (`Anita & Priya`); ambiguous collaborators | **Interim:** whole owner becomes `ambiguous` with a warning; ambiguous collaborators are not stored (not present in the corpus) | ingest SP-ING-25 | No |
| CL-18 | A roster change can alter how an owner resolves, which changes the duplicate key, so the old item is orphaned and a new one created (breaks FR-ID-01 stability); `assign` never merges items | Documented limitation (TC-ING-206). **Possible fix to confirm:** match by shared occurrences (file + raw line) before orphaning | ingest SP-ING-26; done SP-DON-09 | **Yes** (accept limitation or choose the fix) |
| CL-19 | A previously ingested file that is now empty/corrupt/deleted | Its stored occurrences and items stay as they are; a warning is shown; only changed (re-ingested) files cause orphaning (Q-4) | ingest SP-ING-30 | No |
| CL-20 | `list --owner` semantics: do `team` / `everyone` / `group` differ; are collaborators matched; do ambiguous items match full names | All group keywords select all group items; collaborators not matched; ambiguous items match first-name queries only (AC-61) | list SP-LST-04 | No |
| CL-21 | Flag markers beyond the three examples in FR-LST-02, and which flags mean "approx." in emails | `owner!` for unknown owner; `date~` for inferred / ambiguous / approximate / conflict; `date?` for unresolved / invalid; same `date~` group means `(approx.)` | list SP-LST-10; followup SP-FUP-07 | No |
| CL-22 | `done` / `assign` edge cases: `done` on an orphaned item; exit code for multi-ID partial failure; `done` on an item already done from a note records no override; `assign` allowed on any owner kind | Allowed with warning; exit 3 if any ID not found; no override; allowed | done SP-DON-03..05, 09 | No |
| CL-23 | `followup --json` output when there are no items; `--out` overwrite behaviour | `null` and nothing written; overwrite atomically | followup SP-FUP-06, 11 | No |
| CL-24 | Email address details (`{last}` for multi-word surnames); where the agent instructions live (FR-EML-02 says "e.g. a CLAUDE.md section or a skill") | `first` = first word, `last` = remaining words joined; instructions in a `CLAUDE.md` section plus an optional `followup` skill folder | followup SP-FUP-10, 14 | No |

Existing open questions **Q-1 … Q-6** from `requirement.md` §13 keep the defaults stated there; see §5.1 for where each default lands.

## 7. Observations on requirement.md (not modified)

Noted while writing the specs. `requirement.md` was **not** changed; these are recorded so you can decide whether to amend it.

1. **§3.8 table count.** The table has 19 rows, of which 18 are tasks with more than one occurrence. The 19th (`Karan: refund affected customers`) appears once, because its second copy is inside a blockquote and excluded. Test cases treat it as a single-occurrence item (TC-ING-178).
2. **§8.4 sample email order.** The sample lists `Agree on the component API` before `Fix the pagination bug`, both due 2026-09-23. With the ordering rule of FR-FUP-02 plus ID tie-break, the lower ID comes first; that is the pagination item (its earliest occurrence is 09-15, the API item's is 09-18). The sample's IDs are marked illustrative, so this is not treated as a contradiction (TC-FUP-016).
3. **FR-CLI-01 lists four subcommands** while FR-OWN-08 and FR-DON-06 add `assign` and `reopen`. Resolved through CL-01: `assign` in v1, `reopen` deferred.
4. **FR-DUP-06 vs FR-ID-01:** see CL-02.
5. **FR-EXT-31 vs §3.7:** the requirement lists `before` as a due marker but also says `before cutover` is unresolvable; the specs reconcile these through CL-15 (so `before 9 Oct` is read literally as 9 Oct, TC-ING-133).
6. **FR-LST-04 "owner matching nobody"** is read as "no item matches the owner query" (SP-LST-04).

## 8. Skill mapping (for later)

Because every feature is self-contained, each can become a skill without refactoring. This is a note for planning, **not** part of v1 scope.

| Feature folder | Candidate skill | Needs from the binary |
|---|---|---|
| `ingest/` | "Ingest meeting notes" | `actiontrack ingest <folder> --json` |
| `list/` | "Show action items" | `actiontrack list … --json` |
| `done/` | "Mark items done / assign owners" | `actiontrack done`, `actiontrack assign` |
| `followup/` | "Draft follow-up emails" | `actiontrack followup … --json` plus Gmail `create_draft` (never send) |

## 9. Next step

1. Review these specs and the clarification log. The four **blocking** items are CL-01, CL-02, CL-18 (and CL-08 only for custom templates).
2. Approve, or request changes to specific modules or items.
3. After approval, implementation begins in this order: `core` → `done` (smallest feature, exercises store and lock) → `ingest` → `list` → `followup`, test-first, following each module's `plan.md`.

No Go code, dependency installation or implementation has been started.
