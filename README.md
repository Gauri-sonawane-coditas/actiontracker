# actiontrack

A command-line tool that reads your Markdown meeting notes, extracts the action
items, tracks their status, and prepares follow-up email **drafts** for review.
It never sends email.

| Command | What it does |
|---|---|
| `ingest <folder>` | Read every `.md` note in a folder and store the action items |
| `list` | Show stored items, with filters |
| `done <id>…` | Mark items as completed |
| `assign <id> <name>` | Set an item's owner by hand |
| `followup <owner>` | Prepare a follow-up email draft for one person |

## 1. Set up

You need Go 1.22 or newer. There is nothing else to install: the program uses
only the Go standard library.

```bash
cd /home/coditas/Desktop/actionTrack
go build -o actiontrack ./cmd/actiontrack
```

This creates the program `./actiontrack` in the project folder. Run every
command below from this folder as `./actiontrack …`.

To use it from any folder as plain `actiontrack`, install it instead:

```bash
go install ./cmd/actiontrack
export PATH="$PATH:$HOME/go/bin"     # only if ~/go/bin is not already on your PATH
```

Check it works:

```bash
./actiontrack --version
./actiontrack --help
./actiontrack help list              # help for one command
```

## 2. Quick start

```bash
./actiontrack ingest ./notes         # 1. read the notes (do this first)
./actiontrack list                   # 2. see the items
./actiontrack list --status overdue  # 3. what is late?
./actiontrack done 12                # 4. mark item 12 as done
./actiontrack followup "Rahul Mehta" # 5. prepare an email draft for Rahul
```

`ingest` must come first: every other command reads what `ingest` saved. You
do not need to repeat it between commands, only when the notes change.

To try everything without touching your real data, add `--store` with a
throwaway path to every command:

```bash
./actiontrack --store /tmp/demo/store.json ingest ./notes
./actiontrack --store /tmp/demo/store.json list
```

## 3. Commands

### `ingest <folder>`

Reads every `.md` file directly inside the folder (not subfolders), extracts
the meeting date, attendees and action items, and saves them.

```bash
./actiontrack ingest ./notes
./actiontrack ingest ./notes --json       # report as JSON
./actiontrack ingest ./notes --verbose    # explain every decision on stderr
```

What it understands in a note:

* Checklist lines such as `- [ ] Priya to send the revised quote by Friday`
  (`- [x]` means done), `ACTION:` lines, and tables with an `Owner` and an
  `Action` (or `Task`) column. Lines inside code blocks, HTML comments and
  quotes are ignored.
* Relative dates such as `by Friday`, `tomorrow`, `next Tuesday` or
  `end of month` are turned into real dates using the meeting date. Guesses
  are flagged.
* The same task in several meetings becomes one item.
* If it cannot tell which person is meant (two people called Priya), the owner
  is recorded as *ambiguous* instead of guessed. Fix it with `assign`.

Files that cannot be read (empty, binary, over 5 MB, unreadable) are skipped
and reported; they never stop the run. Running `ingest` again on unchanged
notes changes nothing. If you edit a note, matching items are updated and keep
their IDs; a task that disappears from the notes is marked *orphaned* (hidden
from `list` unless you use `--all`), not deleted.

Example report:

```
Files: 35 scanned, 33 ingested, 2 skipped
Items: 96 new, 0 updated, 0 unchanged, 23 merged
Flagged: 7 ambiguous owner, 2 unassigned, 4 inferred date, 3 unresolved date
```

### `list`

Shows stored items. It only reads; it never changes anything.

```bash
./actiontrack list                              # everything active
./actiontrack list --owner Priya                # by owner
./actiontrack list --status open                # open | done | overdue
./actiontrack list --due-before 2026-12-10      # due strictly before a date
./actiontrack list --owner "Rahul Mehta" --status overdue   # filters combine
./actiontrack list --all                        # include orphaned items
./actiontrack list --wide                       # do not shorten long tasks
./actiontrack list --json                       # all details as JSON
```

| Filter | Details |
|---|---|
| `--owner <name>` | A full name (`"Priya Shah"`), first name (`Priya`, also finds items ambiguous between the Priyas), name and initial (`"Priya N."`), `unassigned`, or `group` (also `everyone`, `team`). Not case sensitive. |
| `--status <s>` | `open` = not done and not late; `overdue` = not done and past its due date; `done`. An item due today is still `open`; an item with no due date is never `overdue`. |
| `--due-before <date>` | `YYYY-MM-DD`, `today` or `tomorrow`. Items without a due date are left out. |

Columns:

| Column | Meaning |
|---|---|
| `ID` | The number to give `done` and `assign` |
| `Status` | `open`, `done` or `overdue` |
| `Owner` | `Priya Nair / Priya Shah` means the notes did not say which one |
| `Task`, `Due` | The task text and due date (`-` if none) |
| `Source` | Date and file of the latest meeting that mentioned the item |
| `Flags` | `owner?` ambiguous owner, `owner!` unknown name, `date~` date was inferred or approximate, `date?` date could not be worked out, `orphaned` |

Items are sorted overdue first (oldest due date first), then items with a due
date, then items without one. Whether an item is overdue depends on today's
date when you run the command; check another day with `--today 2026-10-15`.

### `done <id> [<id> …]`

Marks one or more items as completed. IDs are the numbers in the `ID` column
of `list`.

```bash
./actiontrack done 12
./actiontrack done 3 7 9
```

* Marking an item that is already done prints `already done` and changes
  nothing.
* If one ID does not exist, the others are still marked and the command exits
  with code 3.
* A manual `done` is permanent: running `ingest` again does not reopen the
  item, even if a note still shows it unchecked (a warning tells you).
* There is no "undo" command yet.

### `assign <id> <name>`

Sets an item's owner by hand. Use it to resolve items shown as ambiguous
(`owner?`) or unassigned.

```bash
./actiontrack assign 41 "Rahul Mehta"
./actiontrack assign 41 Karan            # a first name works if only one person has it
```

* An ambiguous name (`Priya`) is refused and the candidates are listed.
* You cannot assign to a group or `unassigned`.
* The assignment is permanent across later `ingest` runs.

### `followup <owner>`

Prepares a follow-up email for one person, listing their **overdue** and
**open** items. It prints a draft for review; **it never sends anything and
has no mail or network code.**

```bash
./actiontrack followup "Rahul Mehta"                       # human-readable preview
./actiontrack followup "Rahul Mehta" --json                # to, subject, body, item_ids, warnings
./actiontrack followup "Rahul Mehta" --out draft.json      # also save the JSON to a file
./actiontrack followup "Rahul Mehta" --include-ambiguous   # add items that might be his
```

* The name must identify one person. `Priya` is refused (exit 4) because there
  are two; use the full name. Quote names that contain spaces.
* Items whose owner is ambiguous between this person and someone else are left
  out, with a warning. `--include-ambiguous` lists them in a separate
  "Please confirm whether these are yours" section.
* If the person has nothing open, no draft is produced.
* The email contains only that person's own action items, never meeting
  discussion text.

**Setting the recipient address.** The address is built from the name:
`Rahul Mehta` becomes `rahul.mehta@<domain>`. You must set the domain in the
config file (see below), otherwise `followup` stops with
`email domain not configured`.

**Creating a Gmail draft.** The program only prepares the email. To put it in
Gmail, ask Claude Code (or another agent with the Gmail connector) to do it.
It follows [docs/agent/followup-gmail-draft.md](docs/agent/followup-gmail-draft.md):
it runs `followup … --json` and creates a **draft** with the connector's
`create_draft` tool, and is told never to call any send, reply or forward tool.
You review the draft in Gmail and send it yourself.

## 4. Global options

These work with every command, before or after the command name.

| Option | Meaning |
|---|---|
| `--store <path>` | Use this store file (env `ACTIONTRACK_STORE`) |
| `--config <path>` | Use this config file (env `ACTIONTRACK_CONFIG`) |
| `--today <YYYY-MM-DD>` | Pretend this is today (env `ACTIONTRACK_TODAY`); useful for testing overdue logic |
| `--verbose` | Print diagnostic details to stderr |
| `--help`, `--version` | Help and version |

An option given on the command line beats the environment variable.

## 5. Where data is kept

| What | Default location |
|---|---|
| Store (your items) | `~/.local/share/actiontrack/store.json` (or `$XDG_DATA_HOME/actiontrack/store.json`) |
| Backup of the previous store | `store.json.bak`, next to the store |
| Lock file | `store.json.lock`, next to the store |
| Config (optional) | `~/.config/actiontrack/config.json` |

The store is one readable JSON file, written atomically. It is safe to run
`list` and `followup` while another command is writing. Your notes are only
ever read, never modified.

## 6. Configuration (optional)

Create a JSON file at the config location above, or pass `--config <path>`:

```json
{
  "email": {
    "domain": "example.com",
    "address_template": "{first}.{last}@{domain}",
    "overrides": { "Priya Nair": "pnair@example.com" }
  },
  "ingest": { "max_file_bytes": 5242880 }
}
```

| Key | Meaning | Default |
|---|---|---|
| `email.domain` | Domain for generated addresses. **Required for `followup`** unless every person has an override. | none |
| `email.address_template` | Address pattern; placeholders `{first}`, `{last}`, `{domain}` | `{first}.{last}@{domain}` |
| `email.overrides` | Exact address for named people (no domain needed for them) | none |
| `ingest.max_file_bytes` | Larger note files are skipped | 5242880 (5 MB) |

An unknown key or a wrong type is reported with the key's name.

## 7. Exit codes

| Code | Meaning |
|---|---|
| 0 | Success (warnings and skipped files still count as success) |
| 1 | Runtime problem: store unreadable or corrupt, cannot save, store locked by another run |
| 2 | Bad command, option or value (for example `--status pending`, a missing folder, `followup` with no name) |
| 3 | Not found: unknown item ID, unknown person |
| 4 | Ambiguous: a name that matches several people |

Errors go to stderr and say what to do next. Normal output goes to stdout, so
`--json` output can be piped safely.

## 8. Troubleshooting

| You see | What to do |
|---|---|
| `command not found: actiontrack` | Use `./actiontrack` from the project folder, or install it (section 1) |
| `No action items match.` and a hint to run `ingest` | Nothing is stored yet; run `./actiontrack ingest ./notes` |
| `no action item with ID 101` | IDs come from `list`; check the `ID` column |
| `owner 'Priya' is ambiguous` | Use the full name, for example `"Priya Shah"` |
| `email domain not configured` | Add `email.domain` to the config file |
| `store is locked by another actiontrack process` | Another command is writing; wait a moment and retry |
| `store … is corrupt` | Copy `store.json.bak` over `store.json` to restore the previous version |

## 9. Developing

```bash
go test ./...                 # run all tests
go test -race ./...           # with the race detector
go vet ./...
```

The project is specification-driven: [requirement.md](requirement.md) holds the
requirements, and [specs/](specs/README.md) has a `spec.md`, `plan.md` and
`testcases.md` for each module (`core`, `ingest`, `list`, `done`, `followup`).
