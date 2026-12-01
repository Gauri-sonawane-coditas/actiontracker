# Follow-up emails: Gmail **drafts only**

This document tells an AI agent (for example Claude Code with the Gmail MCP
connector) how to turn `actiontrack followup` output into a Gmail **draft**.
The `actiontrack` binary only renders the email. It has no network or mail
code and can never send anything. **The agent must not send either.**

## The rules

1. **Prepare the payload.** Run
   `actiontrack followup "<full name>" --json`
   and read the JSON document it prints: `to`, `subject`, `body`, `item_ids`,
   `warnings`. Use the person's **full name**. Quote names that contain spaces.

2. **Create the draft with `create_draft` only.** Call the Gmail connector's
   `create_draft` tool (in Claude Code: `mcp__claude_ai_Gmail__create_draft`)
   and pass the payload's values: `to` as a **list with one address**
   (`["<payload.to>"]`: the tool takes an array), `subject` as is, and `body`
   as is in the tool's plain-text `body` field (not `htmlBody`; the body is
   plain text and must not be reformatted as Markdown). Do not change the
   text, and do not set `replyToMessageId`, `cc`, `bcc` or attachments. The
   tool returns the draft's `id` and `viewUrl`.

3. **Never send.** Never call any tool that sends, replies, forwards or
   schedules email. This includes, but is not limited to, `send_message`,
   `reply`, `forward`, and any "send later" or auto-send feature. If you are
   unsure whether a tool sends, do not call it. Creating a draft is the end
   of your job; the human reviews the draft in Gmail and sends it themselves.

4. **React to the exit code.**

   | Exit code | Meaning | What to do |
   |---|---|---|
   | `0` and a JSON object | Payload ready | Create the draft (rule 2) |
   | `0` and the JSON value `null` (or the text `No open items … no draft created.`) | The person has nothing open | Tell the user no draft was needed. Create nothing |
   | `4` | The name is ambiguous (for example `Priya`) | Ask the user which person, then retry with the full name |
   | `3` | Unknown person, or no address can be derived | Report the message; do not guess an address |
   | `2` | Usage or configuration problem (for example `email domain not configured`) | Report the message; do not guess a domain |
   | `1` | Runtime problem (store unreadable, disk error) | Report the message |

5. **Report back.** Tell the user the draft's ID or link returned by
   `create_draft`, and remind them that they must **review and send it
   themselves**. Nothing has been sent.

6. **Show warnings and item IDs.** Show the user the payload's `warnings`
   (for example items that may belong to someone else) and `item_ids`. If a
   warning mentions ambiguous items, offer to run
   `actiontrack followup "<full name>" --include-ambiguous --json` after the
   user has confirmed, or to resolve them with `actiontrack assign <id> "<full name>"`.

## Notes

* Create a draft only when the user asked for one. One draft per person.
* The body contains only that person's own action items. Never add meeting
  discussion text, attendee lists or other people's items to a draft.
* The recipient address comes from the `email` settings in the config file
  (`email.domain`, `email.address_template`, `email.overrides`). If the
  address looks wrong, tell the user instead of editing it.
