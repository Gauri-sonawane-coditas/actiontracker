# followup: Test Cases

| | |
|---|---|
| **Module** | `followup` |
| **Spec** | [spec.md](spec.md) |
| **Fixture** | The store produced by `actiontrack ingest notes/`, `--today 2026-10-15`, and a config with `email.domain = "example.com"`. `#<id>` stands for the item's real ID, which depends on ingest order. |
| **Conventions** | Item lines are shown with the two-space indent and `•`. All outputs are checked as exact text unless a test says "contains". |

## A. Owner resolution

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-FUP-001 | Full name, any case | `followup "rahul MEHTA"` | Payload for Rahul Mehta; exit 0 | SP-FUP-02 | FR-FUP-01 |
| TC-FUP-002 | Unique first name | `followup Karan` | Payload for Karan Joshi | SP-FUP-02 | FR-FUP-01 |
| TC-FUP-003 | Ambiguous Priya | `followup Priya` | exit 4; stderr `owner 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name.`; no stdout payload | SP-FUP-02 | FR-FUP-01, AC-64 |
| TC-FUP-004 | Ambiguous Rahul | `followup Rahul` | exit 4 listing `Rahul Mehta, Rahul Verma` | SP-FUP-02 | FR-FUP-01, AC-64 |
| TC-FUP-005 | Unknown person | `followup Bob` | exit 3; message lists known people | SP-FUP-02 | FR-FUP-01, AC-65 |
| TC-FUP-006 | Group and unassigned values | `followup Everyone`; `followup team`; `followup unassigned`; `followup TBD` | exit 2 each, message explains it is not a person | SP-FUP-02 | FR-FUP-01 |
| TC-FUP-007 | Argument errors | `followup`; `followup Rahul Mehta` (unquoted); `followup X --record-draft`; `followup X --all`; `followup X --out` | exit 2 each | SP-FUP-01 | FR-CLI-03, AC-65 |
| TC-FUP-008 | Unresolved owner name | Hand-built store with an item owned by unresolved `Alex` (not in roster); `followup Alex` | exit 3 | SP-FUP-02 | FR-OWN-05 |

## B. Selection, order and ambiguity

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-FUP-010 | Rahul Mehta's items | `followup "Rahul Mehta"` | Exactly four items, all in **Overdue**: `Open the repo access request` (due 2026-09-03), `Finish login screen` (2026-09-09), `Fix the pagination bug` (2026-09-23), `Agree on the component API` (2026-09-23). Done items (`set up the staging environment`, `deploy the beta to staging`) are absent | SP-FUP-03, 04 | FR-FUP-02, AC-64 |
| TC-FUP-011 | Co-owned item for both owners | `followup "Anita Desai"` and `followup "Rahul Mehta"` | Both contain `Agree on the component API (with Rahul Mehta)` / `(with Anita Desai)` respectively | SP-FUP-03, 07 | FR-FUP-02 |
| TC-FUP-012 | Collaborator excluded | `followup "Priya Nair"` | Does not contain `Collect user feedback on the prototype` (owner Lena Fischer, collaborator Priya Nair) | SP-FUP-03 | FR-OWN-07, Q-2 |
| TC-FUP-013 | Group and unassigned excluded | `followup "Lena Fischer"` | Contains none of the 3 group items or 2 unassigned items | SP-FUP-03 | D-6 |
| TC-FUP-014 | Orphaned and done excluded | Hand-built store: Sam has one orphaned open item and one done item | Neither appears; with nothing else open, TC-FUP-030 applies | SP-FUP-03 | FR-FUP-02 |
| TC-FUP-015 | Overdue and open mix | `--today 2026-09-20 followup "Rahul Mehta"` | Subject `… (2 overdue)`; **Overdue** has `Open the repo access request` (due 2026-09-03, 17 days overdue) and `Finish login screen` (2026-09-09, 11 days overdue); **Open** has `Fix the pagination bug` and `Agree on the component API (with Anita Desai)`, both `due 2026-09-23` with no overdue text | SP-FUP-04, 07, 08 | FR-FUP-02, FR-FUP-05 |
| TC-FUP-016 | Tie order | Same as TC-FUP-010 | `Fix the pagination bug` is listed before `Agree on the component API` (same due date; the lower ID is first, because its earliest occurrence is 09-15 vs 09-18) | SP-FUP-04 | FR-FUP-02 |
| TC-FUP-017 | No-due items last in a section | `followup "Sam Okafor"` | Within **Open**, items with a due date come first; `Share the VPN guide` (`no due date`) is after them | SP-FUP-04 | FR-FUP-02 |
| TC-FUP-018 | Ambiguous items are held back | `followup "Rahul Mehta"` | stderr `warning: 3 item(s) may also belong to Rahul Mehta (IDs …); use --include-ambiguous …`; the 3 items (*rebase the feature branch*, *prepare the architecture overview*, *review Anita's PR*) are not in the body; the payload `warnings` has the same text | SP-FUP-05 | FR-FUP-03 |
| TC-FUP-019 | `--include-ambiguous` | `followup "Rahul Mehta" --include-ambiguous` | After **Open** (absent here) a third section `Please confirm whether these are yours` with, in due order: `Rebase the feature branch (could also be Rahul Verma): due 2026-09-24 (21 days overdue), Team standup, 2026-09-23`; `Prepare the architecture overview (could also be Rahul Verma): due 2026-10-02 (13 days overdue), Q4 planning offsite, 2026-09-30`; `Review Anita's PR (could also be Rahul Verma): due 2026-10-08 (7 days overdue), Team standup, 2026-10-07`. Subject count stays `(4 overdue)`; `item_ids` has 7 IDs, ambiguous ones last; no ambiguity warning | SP-FUP-05, 08 | FR-FUP-03 |

## C. Content

| ID | Scenario | Input | Expected | Spec | Req / AC |
|---|---|---|---|---|---|
| TC-FUP-020 | Golden preview | `followup "Rahul Mehta"` | stdout exactly: `To: rahul.mehta@example.com` / `Subject: Follow-up: your open action items (4 overdue)` / blank / `Hi Rahul,` / blank / `Here is a summary of your action items from recent meetings.` / blank / `Overdue` / `  • #<id> Open the repo access request: due 2026-09-03 (42 days overdue), Team standup, 2026-09-02` / `  • #<id> Finish login screen: due 2026-09-09 (36 days overdue), Quote portal weekly, 2026-09-08` / `  • #<id> Fix the pagination bug: due 2026-09-23 (22 days overdue), Quote portal weekly, 2026-09-22` / `  • #<id> Agree on the component API (with Anita Desai): due 2026-09-23 (22 days overdue), Design review (brain dump), 2026-09-18` / blank / `Could you reply with a quick status update on each?` / blank / `Thanks` | SP-FUP-07..09, 11 | FR-FUP-05, FR-EML-20, FR-EML-21 |
| TC-FUP-021 | Subject variants | Rahul Mehta at `--today 2026-09-01` (nothing overdue yet, 4 open items); at 2026-10-15 | `Follow-up: your open action items` (no parenthesis) vs `… (4 overdue)` | SP-FUP-08 | FR-EML-20 |
| TC-FUP-022 | Day counts | Hand-built item due 2026-10-14 (Today 2026-10-15) and one due 2026-10-13 | `1 day overdue` and `2 days overdue` | SP-FUP-07 | FR-FUP-05 |
| TC-FUP-023 | Approximate marker | `followup "Meera Iyer"` | Contains `Chase Orbit Labs: due 2026-10-09 (approx.) (6 days overdue), Sales pipeline, 2026-10-03` (meeting date was inferred) | SP-FUP-07 | FR-FUP-05, FR-DAT-03 |
| TC-FUP-024 | Approximate marker, ambiguous date | `followup "Sam Okafor"` | Contains `Propose the on-call rotation: due 2026-10-15 (approx.), Q4 planning offsite, 2026-09-30` (mid-October; due today, so open) | SP-FUP-07 | FR-FUP-05 |
| TC-FUP-025 | No due date wording | `followup "Sam Okafor"` | Contains `Share the VPN guide: no due date, Team standup, 2026-09-02` | SP-FUP-07 | FR-FUP-05 |
| TC-FUP-026 | Source is the latest occurrence | `followup "Anita Desai"` | `Share updated wireframes` shows `Quote portal weekly, 2026-09-22` (not 09-15) | SP-FUP-07 | FR-FUP-05, CL-06 |
| TC-FUP-027 | Unknown meeting date | `followup "Sam Okafor"` | Contains `Chase the vendor: no due date, untitled, date unknown` (from `untitled.md`) | SP-FUP-07 | FR-FUP-05 |
| TC-FUP-028 | No discussion text | `followup "Sam Okafor"` | The body contains none of the security-review discussion (`pen-test`, `ex-contractors`, `shared outside this group`) or any other note prose; only the greeting, intro, section headings, item lines and closing | SP-FUP-09 | FR-FUP-06, NFR-07 |
| TC-FUP-029 | Capitalisation | Item whose description starts in lower case | First character is upper-cased; the rest is unchanged | SP-FUP-07 | FR-FUP-05 |
| TC-FUP-030 | No open items | Hand-built store: all of Lena's items done; **no** `email.domain` configured | stdout `No open items for Lena Fischer; no draft created.`; exit 0; no payload; domain not required | SP-FUP-06, 16 | FR-FUP-04 |
| TC-FUP-031 | No items with `--json` / `--out` | Same, with `--json` and `--out p.json` | stdout is `null`; `p.json` is not created; exit 0 | SP-FUP-06, 11 | FR-FUP-04, CL-23 |

## D. Recipient address

| ID | Scenario | Config / input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-FUP-040 | Default template | `email.domain = example.com`; Rahul Mehta | `rahul.mehta@example.com` | SP-FUP-10 | FR-EML-10 |
| TC-FUP-041 | Custom template | `email.address_template = "{last}.{first}@{domain}"` | `mehta.rahul@example.com` | SP-FUP-10 | FR-EML-10 |
| TC-FUP-042 | Override | `email.overrides = {"rahul mehta": "rm@corp.example"}`, no domain | `rm@corp.example`; no error about the domain | SP-FUP-10 | FR-EML-12 |
| TC-FUP-043 | Domain missing | No `email.domain`, no override, person with items | exit 2; `email domain not configured…` | SP-FUP-10 | FR-EML-11 |
| TC-FUP-044 | Unknown placeholder | `email.address_template = "{first}.{surname}@{domain}"` | exit 2; message names `{surname}` | SP-FUP-10 | FR-EML-10 |
| TC-FUP-045 | Normalisation | Hand-built roster names: `José O'Brien`, `Mary van der Berg`, `Anne-Marie Smith-Jones` | `jose.obrien@…`; `mary.vanderberg@…`; `anne-marie.smith-jones@…` | SP-FUP-10 | FR-EML-10 |
| TC-FUP-046 | No surname | Roster person `Cher` with items, no override | exit 3; message `cannot derive an address for 'Cher': no surname…` | SP-FUP-10 | FR-EML-13 |
| TC-FUP-047 | Invalid address | Override `"not an address"` | exit 2; message names the address and that it came from `email.overrides` | SP-FUP-10 | FR-EML-12 |

## E. Output, read-only, determinism

| ID | Scenario | Input | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-FUP-050 | Preview and reminder | `followup "Rahul Mehta"` | stdout as TC-FUP-020; stderr contains `info: nothing was sent. This is a draft payload for review.` | SP-FUP-11 | FR-FUP-07, FR-FUP-08 |
| TC-FUP-051 | JSON shape | `followup "Rahul Mehta" --json` | One JSON object with members in order `to`, `subject`, `body`, `item_ids`, `warnings`; `body` equals the TC-FUP-020 body (with `\n` line breaks); `item_ids` has 4 IDs in email order; `warnings` has exactly 1 entry: the ambiguity warning of TC-FUP-018 (for a person with no ambiguous items it is `[]`) | SP-FUP-11 | FR-FUP-07, FR-CLI-05 |
| TC-FUP-052 | `--out` | `followup "Rahul Mehta" --out p.json` | `p.json` contains the same JSON as `--json`; stdout still shows the preview; exit 0 | SP-FUP-11 | FR-FUP-07 |
| TC-FUP-053 | `--out` failure | `--out /nonexistent/dir/p.json` | exit 1; message has the path and reason; no partial file | SP-FUP-11 | FR-FUP-07 |
| TC-FUP-054 | `--out` replaces atomically | Existing `p.json`; run twice with different `--today` | The file always holds one complete, valid JSON document | SP-FUP-11 | FR-FUP-07 |
| TC-FUP-055 | Read-only and lock-free | Hold the writer lock; run `followup`; compare store bytes | Succeeds; store unchanged | SP-FUP-12 | NFR-STO-06 |
| TC-FUP-056 | Determinism | Run the same command twice (preview, `--json`, `--out`) | Byte-identical outputs | SP-FUP-15 | FR-EML-22, NFR-04 |

## F. Safety and integration

| ID | Scenario | Check | Expected | Spec | Req |
|---|---|---|---|---|---|
| TC-FUP-060 | Cannot send | Static import audit of the whole binary (core TC-CORE-67) and of `internal/followup/...` | No `net`, `net/http`, `net/smtp`, or Gmail/MCP client packages; no function named like `send` that performs I/O | SP-FUP-13 | FR-FUP-08, FR-EML-01, G6 |
| TC-FUP-061 | Agent instructions exist | Inspect the agent-instructions document (location per CL-24) | Contains each of the six points in SP-FUP-14, including the `create_draft`-only rule and the explicit ban on send / reply / forward tools | SP-FUP-14 | FR-EML-02, FR-EML-03 |
| TC-FUP-062 | After `assign` | Ambiguous item assigned to Rahul Mehta (see TC-DON-030); `followup "Rahul Mehta"` | The item is in the main sections; the ambiguity warning now counts 2 items | SP-FUP-03, 05 | FR-OWN-08, FR-FUP-03 |
| TC-FUP-063 | Corrupt store | Truncated store | exit 1; message has the path | SP-FUP-16 | NFR-STO-05 |

---

## Coverage

| Spec item | Test cases |
|---|---|
| SP-FUP-01 | TC-FUP-007 |
| SP-FUP-02 | TC-FUP-001..008 |
| SP-FUP-03 | TC-FUP-010..014, 062 |
| SP-FUP-04 | TC-FUP-010, 015..017 |
| SP-FUP-05 | TC-FUP-018, 019, 062 |
| SP-FUP-06 | TC-FUP-030, 031 |
| SP-FUP-07 | TC-FUP-011, 015, 022..027, 029 |
| SP-FUP-08 | TC-FUP-015, 019, 021 |
| SP-FUP-09 | TC-FUP-020, 028 |
| SP-FUP-10 | TC-FUP-040..047 |
| SP-FUP-11 | TC-FUP-020, 031, 050..054 |
| SP-FUP-12 | TC-FUP-055 |
| SP-FUP-13 | TC-FUP-060 |
| SP-FUP-14 | TC-FUP-061 |
| SP-FUP-15 | TC-FUP-056 |
| SP-FUP-16 | TC-FUP-030, 043, 063 |

### Acceptance criteria assigned to this module
AC-64 → TC-FUP-003, 004, 010, 020 · AC-65 → TC-FUP-005, 007.
