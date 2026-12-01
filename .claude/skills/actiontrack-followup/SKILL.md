---
name: actiontrack-followup
description: Prepare a follow-up email for one person's open and overdue action items from actiontrack, and create it as a Gmail DRAFT (never send). Use when the user asks to follow up with someone, chase their action items, or draft a reminder email from meeting notes.
---

# actiontrack follow-up: Gmail drafts only

Turn `actiontrack followup` output into a Gmail **draft** for the user to
review. Full reference: `docs/agent/followup-gmail-draft.md`.

## Hard rules

* Create the draft with the Gmail connector's **`create_draft`** tool only
  (`mcp__claude_ai_Gmail__create_draft`).
* **Never** call `send_message`, `reply`, `forward`, or any tool that sends,
  replies, forwards or schedules email. If unsure whether a tool sends, do not
  call it. The user sends the draft themselves.
* Create a draft only when the user asked for one. One draft per person.

## Steps

1. Make sure the notes are ingested. If the user has not run it yet:
   `./actiontrack ingest ./notes` (from the project root; build first with
   `go build -o actiontrack ./cmd/actiontrack` if `./actiontrack` is missing).
2. Get the payload, using the person's **full name**:
   `./actiontrack followup "<full name>" --json`
   It prints `{to, subject, body, item_ids, warnings}`.
3. Handle the exit code:

   | Exit | Meaning | Do |
   |---|---|---|
   | 0 + JSON object | Payload ready | Go to step 4 |
   | 0 + `null` | Nothing open for this person | Tell the user no draft is needed; stop |
   | 4 | Name is ambiguous (e.g. "Priya") | Ask the user which person, retry with the full name |
   | 3 | Unknown person, or no address can be derived | Report the message; do not guess an address |
   | 2 | Usage or config problem (e.g. `email domain not configured`) | Report the message; ask for the domain; do not guess |
   | 1 | Runtime problem | Report the message |

4. Call `create_draft` with:
   * `to`: a list with one address, `["<payload.to>"]`
   * `subject`: the payload's `subject`, unchanged
   * `body`: the payload's `body`, unchanged, plain text (no `htmlBody`, no
     Markdown). Do not set `cc`, `bcc`, attachments or `replyToMessageId`.
5. Verify (optional but recommended): `get_draft` on the returned `id` and
   confirm `labelIds` contains `DRAFT`.
6. Tell the user: the draft's link (`viewUrl`), who it is addressed to, the
   `item_ids`, any `warnings` (for example items that may belong to someone
   else), and that **nothing was sent**; they must review and send it.

## If the payload has warnings about ambiguous items

Do not add those items yourself. Offer one of:
`./actiontrack followup "<full name>" --include-ambiguous --json` (after the
user confirms), or resolving them with
`./actiontrack assign <id> "<full name>"` and re-running.
