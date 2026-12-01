# core: Test Cases

| | |
|---|---|
| **Module** | `core` |
| **Spec** | [spec.md](spec.md) |
| **Conventions** | Unless stated otherwise, Today = `2026-10-15` and the store is in a temporary directory. "exit N" means the process exit code. |

## 1. Model and status

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-CORE-01 | Owner display text per kind | person {Anita Desai, Rahul Mehta}; ambiguous {Priya Nair, Priya Shah}; group `Everyone`; unassigned `TBD`; unknown `Alex` | `Anita Desai & Rahul Mehta`; `Priya Nair / Priya Shah`; `Everyone`; `(unassigned)`; `Alex` | SP-CORE-03 | FR-OWN-01, FR-OWN-05 |
| TC-CORE-02 | Item round-trips through the store with all fields | An item with 3 occurrences, collaborators, overrides and flags | Identical after save + load | SP-CORE-01, 02, 02a | NFR-STO-07 |
| TC-CORE-03 | Flag set is closed | Decoding a store containing flag `foo` | Load fails as structurally invalid (exit 1) | SP-CORE-05, 14 | NFR-STO-05 |
| TC-CORE-04 | Done item | state=done, due 2026-09-01 | `done` | SP-CORE-06 | §7.4 |
| TC-CORE-05 | Past due, open | state=open, due 2026-10-14 | `overdue` | SP-CORE-06 | §7.4 |
| TC-CORE-06 | Due today | state=open, due 2026-10-15 | `open` (not overdue) | SP-CORE-06 | §7.4 |
| TC-CORE-07 | No due date | state=open, no due | `open`, never `overdue` | SP-CORE-06 | FR-DAT-04 |
| TC-CORE-08 | Statuses mutually exclusive | Each of TC-04..07 | Exactly one displayed status each | SP-CORE-06 | D-9 |

## 2. Today and CLI dates

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-CORE-09 | Flag overrides env | `--today 2026-10-15`, `ACTIONTRACK_TODAY=2026-01-01` | Today = 2026-10-15 | SP-CORE-07 | FR-CLI-02 |
| TC-CORE-10 | Env used when no flag | `ACTIONTRACK_TODAY=2026-09-20` | Today = 2026-09-20 | SP-CORE-07 | FR-CLI-02 |
| TC-CORE-11 | Default is system local date | No flag or env, fake system clock 2026-12-01 23:30 local | Today = 2026-12-01 | SP-CORE-07 | CL-07 |
| TC-CORE-12 | Invalid `--today` | `--today 15/10/2026`; `--today today` | exit 2, message names `--today` | SP-CORE-07 | FR-CLI-03 |
| TC-CORE-13 | Valid ISO date | `2026-09-05` | 2026-09-05 | SP-CORE-07a | FR-LST-06 |
| TC-CORE-14 | Impossible dates | `2026-02-30`, `2026-13-01` | Usage error (exit 2) | SP-CORE-07a | FR-LST-06, AC-62 |
| TC-CORE-15 | Keywords | `today`, `TOMORROW` | 2026-10-15, 2026-10-16 | SP-CORE-07a | FR-LST-06 |
| TC-CORE-16 | Phrases rejected | `next week`, `Friday`, empty string | Usage error (exit 2) | SP-CORE-07a | FR-LST-06 |
| TC-CORE-17 | Non-padded ISO rejected | `2026-9-5` | Usage error (exit 2) | SP-CORE-07a | FR-LST-06 |

## 3. People

Fixture: note records from the 33 parseable sample notes (§3.1 of requirement.md).

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-CORE-18 | Roster from corpus | Note records of the corpus | 9 people: Anita Desai, Karan Joshi, Lena Fischer, Meera Iyer, Priya Nair, Priya Shah, Rahul Mehta, Rahul Verma, Sam Okafor | SP-CORE-08 | FR-EXT-15 |
| TC-CORE-19 | Roster normalisation | Attendees ` priya nair ` and `Priya Nair,` | One roster entry | SP-CORE-08 | FR-OWN-06 |
| TC-CORE-20 | Full-name match | `Priya Nair` vs roster | {Priya Nair} | SP-CORE-09 | FR-OWN-02 |
| TC-CORE-21 | Initial match | `Priya N.`, `Priya S`, `priya n.` | {Priya Nair}, {Priya Shah}, {Priya Nair} | SP-CORE-09 | FR-OWN-02, AC-31 |
| TC-CORE-22 | First-name match, ambiguous | `Priya` vs roster | {Priya Nair, Priya Shah} | SP-CORE-09 | FR-OWN-04 |
| TC-CORE-23 | First-name match against a subset | `Rahul` vs {Rahul Verma, Priya Shah} | {Rahul Verma} | SP-CORE-09 | FR-OWN-02 |
| TC-CORE-24 | Handle form | `@anita:` vs roster | {Anita Desai} | SP-CORE-09 | FR-OWN-06, AC-33 |
| TC-CORE-25 | No match | `Alex` | {} | SP-CORE-09 | FR-OWN-05 |
| TC-CORE-26 | Keywords | `Everyone`, `TEAM`, `all`, `Someone`, `TBD`, `owner`, `nobody` | group ×3, unassigned ×4 | SP-CORE-10 | FR-OWN-01, AC-34 |
| TC-CORE-27 | LookupPerson unique | `rahul mehta` | person(Rahul Mehta) | SP-CORE-11 | FR-FUP-01 |
| TC-CORE-28 | LookupPerson ambiguous / none | `Priya`; `Bob` | ambiguous(Priya Nair, Priya Shah); none | SP-CORE-11 | FR-FUP-01, AC-64, AC-65 |
| TC-CORE-29 | LookupPerson special values | `group`, `unassigned` | group; unassigned | SP-CORE-11 | FR-LST-04 |

## 4. Store

| ID | Scenario | Input / setup | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-CORE-30 | Path precedence | `--store a.json` + `ACTIONTRACK_STORE=b.json` | `a.json` used | SP-CORE-12 | FR-CLI-02 |
| TC-CORE-31 | Env path | `ACTIONTRACK_STORE=b.json` only | `b.json` used | SP-CORE-12 | NFR-STO-01 |
| TC-CORE-32 | Default path per OS | Linux with `XDG_DATA_HOME=/x`; Linux unset; macOS; Windows | `/x/actiontrack/store.json`; `~/.local/share/…`; `~/Library/Application Support/…`; `%LocalAppData%\…` | SP-CORE-12 | NFR-STO-01 |
| TC-CORE-33 | Schema version written | Save an empty store | JSON contains `"schema_version": 1` and `"next_id": 1` | SP-CORE-13 | NFR-STO-02 |
| TC-CORE-34 | Byte-stable output | Save the same content twice, with items inserted in different orders | Byte-identical files | SP-CORE-13 | NFR-04 |
| TC-CORE-35 | Missing store | Path does not exist | Empty store, no error, no file created by the load | SP-CORE-14 | NFR-STO-04 |
| TC-CORE-36 | Newer schema | `schema_version: 99` | exit 1, message mentions a newer version, file unchanged (checksum) | SP-CORE-14 | NFR-STO-02 |
| TC-CORE-37 | Corrupt JSON | Truncated file | exit 1, message has path and parse error, file unchanged | SP-CORE-14 | NFR-STO-05 |
| TC-CORE-38 | Corrupt with backup present | Corrupt store + valid `.bak` | As TC-37, and the message suggests restoring `<store>.bak` | SP-CORE-14 | NFR-STO-05 |
| TC-CORE-39 | Directory created | Store path in a non-existent nested directory | Directory created, store written | SP-CORE-15 | NFR-STO-04 |
| TC-CORE-40 | Backup on save | Save v1, then save v2 | Store = v2, `.bak` = v1 | SP-CORE-15 | NFR-STO-05 |
| TC-CORE-41 | Write failure leaves store intact | Store directory made read-only after the first save; attempt a second save | Persistence error (exit 1), store = v1, no temp file left | SP-CORE-15 | NFR-STO-03, AC-66 |
| TC-CORE-42 | Simulated crash before rename | Fault injection after the temp write, before rename | Store = previous version, still valid JSON | SP-CORE-15 | NFR-STO-03 |
| TC-CORE-43 | IDs increase | Allocate 3 IDs on an empty store | 1, 2, 3; `next_id` = 4 persisted | SP-CORE-16 | FR-ID-01 |
| TC-CORE-44 | IDs never reused | Item 3 orphaned; allocate a new one | New ID = 4 | SP-CORE-16 | FR-ID-01 |
| TC-CORE-45 | Second writer waits, then fails | Hold the lock in a helper process for 10 s; start a writer | Writer fails after ~5 s, exit 1, "store is locked…" | SP-CORE-17 | NFR-STO-06 |
| TC-CORE-46 | Readers don't block | Hold the lock; run a read-only load | Load succeeds immediately | SP-CORE-17 | NFR-STO-06 |

## 5. Configuration

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-CORE-47 | Precedence | `--config a.json`, `ACTIONTRACK_CONFIG=b.json` | `a.json` used | SP-CORE-18 | FR-CLI-02 |
| TC-CORE-48 | Default file missing | No flag or env, no default file | Empty config; `ingest.max_file_bytes` = 5 242 880 | SP-CORE-18, 19 | FR-ING-05 |
| TC-CORE-49 | Explicit file missing | `--config nope.json` | exit 2, message names the path | SP-CORE-18 | FR-CLI-03 |
| TC-CORE-50 | Unknown key | `{"email": {"domian": "x"}}` | exit 2, message names `email.domian` | SP-CORE-18 | FR-CLI-07 |
| TC-CORE-51 | Wrong type | `{"ingest": {"max_file_bytes": "big"}}` | exit 2, message names the key | SP-CORE-18 | FR-CLI-07 |
| TC-CORE-52 | All keys parsed | A file with every key from SP-CORE-19 | Values available to features | SP-CORE-19 | FR-EML-10..12, FR-EML-21 |

## 6. Command-line shell

| ID | Scenario | Command | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-CORE-53 | Subcommands listed | `actiontrack --help` | Lists ingest, list, done, assign, followup; exit 0 | SP-CORE-20 | FR-CLI-01 |
| TC-CORE-54 | Version | `actiontrack --version` | Version string on stdout, exit 0 | SP-CORE-20 | FR-CLI-01 |
| TC-CORE-55 | Global flags in either position | `actiontrack --today 2026-10-15 list` and `actiontrack list --today 2026-10-15` | Same behaviour | SP-CORE-20 | FR-CLI-02 |
| TC-CORE-56 | Help has examples | `actiontrack help <cmd>` for each subcommand | Summary, usage, flags and ≥1 example; exit 0 | SP-CORE-28 | NFR-08 |
| TC-CORE-57 | No subcommand | `actiontrack` | Usage on stderr, exit 2 | SP-CORE-21 | FR-CLI-03 |
| TC-CORE-58 | Unknown subcommand | `actiontrack frobnicate` | `error: unknown command "frobnicate"` + usage on stderr, exit 2 | SP-CORE-21 | FR-CLI-03 |
| TC-CORE-59 | Unknown flag | `actiontrack list --colour` | stderr error + list usage, exit 2 | SP-CORE-21 | FR-CLI-03 |
| TC-CORE-60 | Streams | Any command producing warnings | Warnings only on stderr; stdout has no `warning:` lines | SP-CORE-22 | FR-CLI-04 |
| TC-CORE-61 | Exit-code mapping | Errors of each category raised from a stub command | 1 / 2 / 3 / 4 respectively; success = 0 | SP-CORE-23 | FR-CLI-06 |
| TC-CORE-62 | Message format | Not-found error for input `42` | Message contains `42` and a hint | SP-CORE-24 | FR-CLI-07 |
| TC-CORE-63 | JSON helper | Value with nil fields and dates | snake_case keys, `YYYY-MM-DD`, `null`, stable key order, a single document | SP-CORE-25 | FR-CLI-05 |
| TC-CORE-64 | Panic recovered | Stub command that panics | `error: internal error: …` on stderr, exit 1, no stack trace | SP-CORE-26 | NFR-05 |
| TC-CORE-65 | Verbose stack | Same with `--verbose` | Stack trace on stderr | SP-CORE-26, 27 | NFR-05, NFR-09 |

## 7. Build and determinism

| ID | Scenario | Check | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-CORE-66 | Static build | Build with `CGO_ENABLED=0` for linux/amd64, darwin/arm64, windows/amd64 | All succeed; a single binary each | SP-CORE-29 | NFR-01, D-5 |
| TC-CORE-67 | No network | Static check: no `net/http`, `net` dial or SMTP packages in the import graph | None found | SP-CORE-29 | NFR-02, FR-EML-01 |
| TC-CORE-68 | Determinism | Run the full CLI suite twice with `--today` fixed and a fresh store | Identical stdout, stderr and store bytes | SP-CORE-30 | NFR-04 |

## 8. Coverage

| Spec item | Test cases |
|---|---|
| SP-CORE-01, 02, 02a, 04 | TC-CORE-02 (item, occurrence, note record and due-value round-trip) |
| SP-CORE-03 | TC-CORE-01 |
| SP-CORE-05 | TC-CORE-03 |
| SP-CORE-06 | TC-CORE-04..08 |
| SP-CORE-07 | TC-CORE-09..12 |
| SP-CORE-07a | TC-CORE-13..17 |
| SP-CORE-08 | TC-CORE-18..19 |
| SP-CORE-09 | TC-CORE-20..25 |
| SP-CORE-10 | TC-CORE-26 |
| SP-CORE-11 | TC-CORE-27..29 |
| SP-CORE-12 | TC-CORE-30..32 |
| SP-CORE-13 | TC-CORE-33..34 |
| SP-CORE-14 | TC-CORE-35..38 |
| SP-CORE-15 | TC-CORE-39..42 |
| SP-CORE-16 | TC-CORE-43..44 |
| SP-CORE-17 | TC-CORE-45..46 |
| SP-CORE-18..19 | TC-CORE-47..52 |
| SP-CORE-20 | TC-CORE-53..55 |
| SP-CORE-21 | TC-CORE-57..59 |
| SP-CORE-22 | TC-CORE-60 |
| SP-CORE-23 | TC-CORE-61 |
| SP-CORE-24 | TC-CORE-62 |
| SP-CORE-25 | TC-CORE-63 |
| SP-CORE-26 | TC-CORE-64, 65 |
| SP-CORE-27 | TC-CORE-65 (verbose flag plumbing); per-line trace content is tested in ingest TC-ING-221 |
| SP-CORE-28 | TC-CORE-56 |
| SP-CORE-29 | TC-CORE-66..67 |
| SP-CORE-30 | TC-CORE-34, TC-CORE-68 |
