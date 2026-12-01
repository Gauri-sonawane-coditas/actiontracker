# actiontrack

A Go CLI that reads Markdown meeting notes, extracts and tracks action items,
and prepares follow-up email drafts. Built spec-first: see `requirement.md`
and `specs/` (one folder per module with `spec.md`, `plan.md`, `testcases.md`).

* Build and test: `go build ./cmd/actiontrack` and `go test ./...`
* Commands: `ingest`, `list`, `done`, `assign`, `followup`
* Standard library only; no network code anywhere in the binary.

## Follow-up emails: Gmail drafts only

To prepare a follow-up email, run `actiontrack followup "<full name>" --json`
and create the Gmail **draft** with the Gmail connector's `create_draft` tool,
using the payload's `to` (as a one-item list), `subject` and `body` (plain text).

**Never send email.** Never call `send_message`, `reply`, `forward` or any
other tool that sends, replies, forwards or schedules. The user reviews the
draft in Gmail and sends it themselves.

Full instructions, including how to handle each exit code:
[docs/agent/followup-gmail-draft.md](docs/agent/followup-gmail-draft.md).
