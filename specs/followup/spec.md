# followup: Specification

| | |
|---|---|
| **Module** | `followup` (feature: `actiontrack followup <owner>`) |
| **Status** | Draft for review |
| **Source** | [requirement.md](../../requirement.md) v1.0 (approved), §4.5 and §8 |
| **Depends on** | [core](../core/spec.md) only |
| **Related** | [plan.md](plan.md) · [testcases.md](testcases.md) · [specs/README.md](../README.md) |

## 1. Purpose

`followup` prepares a follow-up email **draft payload** for one person, listing their open and overdue action items. The CLI only **renders** the email (decision D-1). An MCP-capable agent (for example Claude Code with the Gmail connector) creates the Gmail **draft** from the payload. Nothing in this module can send email, and the human reviewer sends it manually.

```
actiontrack followup "Rahul Mehta" --json
        │  {to, subject, body, item_ids, warnings}
        ▼
Agent ──► Gmail MCP: create_draft   (never a send / reply / forward tool)
        ▼
Reviewer checks the draft in Gmail and sends it themselves
```

The module is read-only: it never modifies the store and never takes the writer lock.

### 1.1 In scope
Resolving the owner · selecting and ordering items · subject and body text · recipient address derivation · preview, JSON and file output · the agent-instructions deliverable.

### 1.2 Out of scope
Creating the Gmail draft (done by the agent, outside the binary) · any network or mail capability (FR-EML-01) · recording the draft ID in the store (`--record-draft`, deferred) · `followup --all` (Q-6, deferred) · custom body templates until CL-08 is answered.

---

## 2. Command

### SP-FUP-01 Syntax
```
actiontrack followup <owner> [--include-ambiguous] [--json] [--out <file>]
```
Exactly one positional argument, `<owner>`; names with spaces must be quoted. Plus the global flags (core SP-CORE-20). A missing or extra positional argument, an unknown flag (including the deferred `--record-draft` and `--all`) and a missing flag value are usage errors (exit 2).

---

## 3. Choosing the person and the items

### SP-FUP-02 Owner resolution (FR-FUP-01)
`<owner>` is resolved with core `LookupPerson` (core SP-CORE-11) against the roster:

| Result | Outcome |
|---|---|
| `person(name)` | Continue |
| `ambiguous(candidates)` | Exit 4: `error: owner 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name.` |
| `none` | Exit 3: `error: no person matches 'Bob'. Known people: <roster>.` |
| `group` or `unassigned` | Exit 2: `error: follow-ups are for one person; 'Everyone' is a group` / `… 'unassigned' is not a person` |

A unique first name (`Karan`) or a full name in any letter case resolves to the person. A name that exists only as an unresolved owner (kind `unknown`) is not in the roster and therefore exits 3.

### SP-FUP-03 Item selection (FR-FUP-02, Q-2)
An item is included when **all** hold:
- its stored (effective) owner is of kind `person` and its owner names **include** the resolved person (co-owned items are included for every co-owner);
- it is **not** orphaned;
- its displayed status (core SP-CORE-06, using Today) is `overdue` or `open`.

Excluded: done items, orphaned items, group and unassigned items, items where the person is only a **collaborator**, and ambiguous-owner items (SP-FUP-05).

### SP-FUP-04 Sections and order (FR-FUP-02)
Items are grouped into **Overdue** then **Open**. Within a section: due date ascending, items without a due date last, ties by ID ascending.

### SP-FUP-05 Ambiguous-owner items (FR-FUP-03)
*Candidates* are non-orphaned, not-done items whose owner kind is `ambiguous` and whose candidate list includes the resolved person.

- **Default:** they are **not** included. If there is at least one, stderr gets `warning: <n> item(s) may also belong to <name> (IDs <list>); use --include-ambiguous to list them, or 'actiontrack assign' to resolve them`, and the same text is added to the payload's `warnings`.
- **With `--include-ambiguous`:** they are added as a third section, **after** Open, headed exactly `Please confirm whether these are yours`, ordered like the other sections, and each line carries the annotation `(could also be <other candidates>)` (SP-FUP-07). No warning is issued for them, and their IDs are part of `item_ids`.

### SP-FUP-06 No items (FR-FUP-04, CL-23)
If, after selection, there are no items in any section, the command prints `No open items for <full name>; no draft created.` to stdout, exits **0** and produces **no** payload: nothing is written for `--out`, and with `--json` stdout is the single JSON value `null`. This check comes **before** address derivation (SP-FUP-16), so a missing email domain does not matter in this case.

---

## 4. Email content

### SP-FUP-07 Item line (FR-FUP-05)
Each item is one line, indented by two spaces and starting with `• `:

```
  • #<id> <Description>[ (with <other owners>)][ (could also be <others>)]: <due part>, <title>, <meeting date>
```

| Part | Rule |
|---|---|
| `<Description>` | The item's description with its first character upper-cased |
| `(with …)` | Present for co-owned items: the other owners' full names, joined by `, ` |
| `(could also be …)` | Present only in the ambiguous section: the other candidates, joined by `, ` |
| `<due part>` | `due <YYYY-MM-DD>` · or `no due date` when there is no resolved due date |
| ` (approx.)` | Appended after the date when the item has any of the flags `date_inferred`, `date_ambiguous`, `date_approximate`, `date_conflict` (same group as `date~` in `list`, CL-21) |
| ` (<n> days overdue)` | Appended for overdue items: `n` = Today − due date in whole days; `1 day overdue` when n = 1 |
| `<title>`, `<meeting date>` | Title and meeting date of the item's **latest occurrence** (the governing occurrence, ingest SP-ING-27; CL-06). A missing date is written `date unknown` |

Example (Today 2026-10-15):
`  • #14 Finish login screen: due 2026-09-09 (36 days overdue), Quote portal weekly, 2026-09-08`

### SP-FUP-08 Subject (FR-EML-20)
`Follow-up: your open action items (<n> overdue)` where `n` is the number of items in the **Overdue** section; when `n` is 0 the parenthesis is omitted: `Follow-up: your open action items`. Items from the ambiguous section never count.

### SP-FUP-09 Body (FR-EML-21, FR-FUP-06)
Plain text, `\n` line endings, built exactly as:

```
Hi <First name>,

Here is a summary of your action items from recent meetings.

Overdue
<item lines>

Open
<item lines>

Please confirm whether these are yours
<item lines>

Could you reply with a quick status update on each?

Thanks
```

- A section (heading, its lines and the following blank line) is written only if it has items.
- `<First name>` is the first word of the person's full name.
- The body contains **only** this text and the item lines. It never contains discussion text, attendee lists or any other note content (FR-FUP-06, NFR-07): for instance the confidentiality notes of the security review must never appear.
- A configurable body template (`email.body_template`, core SP-CORE-19) is **not specified until CL-08 is answered**; v1 builds use the built-in text above.

### SP-FUP-10 Recipient address (FR-EML-10..13, D-2, CL-24)
Resolution order for `to`:

1. **Override.** `email.overrides` (core SP-CORE-19) has an entry whose key equals the person's full name (case-insensitive): that address is used and no domain is needed.
2. **Template.** `email.address_template` (default `{first}.{last}@{domain}`) with placeholders `{first}`, `{last}`, `{domain}`:
   - `first` = the first word of the full name; `last` = everything after the first word, with spaces removed;
   - both parts are lower-cased, diacritics removed (e.g. `é` → `e`), and apostrophes removed (`O'Brien` → `obrien`); other characters are kept;
   - `domain` = `email.domain`.
3. **Failures** (checked only when there are items to send, SP-FUP-06):

| Condition | Result |
|---|---|
| Template needs `{domain}` and `email.domain` is not configured | Exit 2: `error: email domain not configured. Set email.domain in the config file (see --config).` |
| Template contains a placeholder other than the three above | Exit 2, message names the placeholder |
| The person's name has no surname (single word) and no override | Exit 3: `error: cannot derive an address for '<name>': no surname. Add an entry to email.overrides.` |
| The resulting address does not contain exactly one `@` or contains whitespace | Exit 2, message names the address and its source (override or template) |

---

## 5. Output

### SP-FUP-11 Output modes (FR-FUP-07, CL-23)
- **Default (preview).** stdout shows the draft for review, in this layout: `To: <address>`, `Subject: <subject>`, a blank line, then the body. stderr additionally prints `info: nothing was sent. This is a draft payload for review.`
- **`--json`.** stdout is one JSON document (core SP-CORE-25) with members in this order: `to` (string), `subject` (string), `body` (string), `item_ids` (array of IDs in the order the items appear in the email, including ambiguous ones when included), `warnings` (array of strings; empty when none). Human-oriented messages go to stderr only.
- **`--out <file>`.** The JSON payload (identical to the `--json` document) is written to `<file>`, replacing an existing file, by writing a temporary file in the same directory and renaming it. stdout is the preview or, with `--json`, the document. A write failure (missing directory, no permission) exits 1 with the path and reason, after the preview has been printed or not (no payload is considered delivered).

All three outputs are produced only when a payload exists (SP-FUP-06).

### SP-FUP-12 Read-only (NFR-STO-06)
The command loads the store without locking and never writes it. Atomic saves by other processes cannot produce a partial read (core SP-CORE-15).

### SP-FUP-13 Never sends (G6, FR-FUP-08, FR-EML-01)
- The followup package and the binary contain **no** code that sends email, opens network connections or talks to Gmail. The static import check in core SP-CORE-29/TC-CORE-67 enforces this for the whole binary.
- The payload is the only artifact. Turning it into a draft is the agent's job (SP-FUP-14).

### SP-FUP-14 Agent instructions (FR-EML-02, FR-EML-03, CL-24)
The repository delivers written instructions for MCP-capable agents (location proposed in CL-24). They must state, at least:

1. To prepare a follow-up, run `actiontrack followup "<full name>" --json` and read `to`, `subject`, `body`.
2. To create the Gmail draft **only** with the Gmail connector's `create_draft` tool, passing those three values.
3. **Never** to call any tool that sends, replies or forwards (for example `send_message`, `reply`, `forward`), and never to schedule or auto-send.
4. How to react to exit codes: **4** (ambiguous name: ask the user which person), **3** (unknown person or no derivable address), **2** (usage or configuration problem: report it), and the "no open items" case (tell the user no draft was needed).
5. To report the created draft's ID or link back to the user, and to remind them that they must review and send it themselves.
6. That the `warnings` and item IDs in the payload should be shown to the user (for example ambiguous items).

Recording the draft ID in the store (`--record-draft`, FR-EML-03 MAY) is deferred.

### SP-FUP-15 Determinism (FR-EML-22, NFR-04)
For the same store, Today and configuration, the preview, JSON and file contents are byte-identical across runs.

---

## 6. Errors and exit codes

### SP-FUP-16 Order of checks and exit codes (FR-CLI-06)
Checks run in this order; the first failure decides the outcome.

| # | Check | Failure exit |
|---|---|---|
| 1 | Arguments, flags, `--today`, config file validity | 2 |
| 2 | Store load (corrupt, newer schema) | 1 |
| 3 | Owner resolution (SP-FUP-02) | 2 (group/unassigned), 3 (unknown), 4 (ambiguous) |
| 4 | Item selection; none found → message, **exit 0** (SP-FUP-06) | 0 |
| 5 | Address derivation (SP-FUP-10) | 2 or 3 |
| 6 | `--out` write | 1 |
| | Success | 0 |

---

## 7. Deferred (CL-01)
`--record-draft`, `followup --all` (Q-6), including collaborator items (Q-2), custom body templates (CL-08), and any attachment or HTML body.

---

## 8. Traceability

| Requirement | Spec items |
|---|---|
| FR-FUP-01 | SP-FUP-02 |
| FR-FUP-02 | SP-FUP-03, SP-FUP-04 |
| FR-FUP-03 | SP-FUP-05 |
| FR-FUP-04 | SP-FUP-06 |
| FR-FUP-05 | SP-FUP-07 |
| FR-FUP-06, NFR-07 | SP-FUP-09 |
| FR-FUP-07 | SP-FUP-11 |
| FR-FUP-08 | SP-FUP-13 |
| FR-EML-01 | SP-FUP-12, SP-FUP-13 |
| FR-EML-02 | SP-FUP-14 |
| FR-EML-03 | SP-FUP-14 (agent reports the draft); recording deferred |
| FR-EML-10 | SP-FUP-10 |
| FR-EML-11 | SP-FUP-10 |
| FR-EML-12 | SP-FUP-10 |
| FR-EML-13 | SP-FUP-10 |
| FR-EML-20 | SP-FUP-08 |
| FR-EML-21 | SP-FUP-09 (built-in text; template pending CL-08) |
| FR-EML-22 | SP-FUP-15 |
| FR-DAT-03 (approx. in email) | SP-FUP-07 |
| D-1, D-2, D-6, G6 | SP-FUP-02, 10, 13 |
| FR-CLI-05, FR-CLI-06 | SP-FUP-11, SP-FUP-16 |
| Q-2, Q-6 | SP-FUP-03, SP-FUP-07 (deferred) |
| AC-64, AC-65 | SP-FUP-02, 03, 04, 10, 16 |

## 9. Open clarifications affecting this module
See the [clarification log](../README.md#6-clarification-log): CL-06 (source shown), CL-08 (body template), CL-21 (which flags mean "approx."), CL-23 (JSON when no items, `--out` overwrite), CL-24 (address derivation details, location of agent instructions).
