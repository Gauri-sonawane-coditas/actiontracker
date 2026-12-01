// Package followup implements `actiontrack followup <owner>`: it renders a
// follow-up email draft payload for one person. It never sends email and has
// no network code; an agent turns the payload into a Gmail draft with
// create_draft (specs/followup, docs/agent/followup-gmail-draft.md).
package followup

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
	"actiontrack/internal/core/people"
	"actiontrack/internal/core/store"
)

// Payload is the draft payload (SP-FUP-11); members appear in this order.
type Payload struct {
	To       string   `json:"to"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
	ItemIDs  []int    `json:"item_ids"`
	Warnings []string `json:"warnings"`
}

// Command returns the `followup` subcommand.
func Command() *cli.Command {
	return &cli.Command{
		Name:    "followup",
		Summary: "Prepare a follow-up email draft for one person's open and overdue items (never sends)",
		Usage:   "followup <owner> [--include-ambiguous] [--json] [--out <file>]",
		Examples: []string{
			`actiontrack followup "Rahul Mehta"`,
			`actiontrack followup Karan --json`,
			`actiontrack followup "Rahul Mehta" --include-ambiguous --out draft.json`,
		},
		Build: func(fs *flag.FlagSet) cli.RunFunc {
			incl := fs.Bool("include-ambiguous", false, "also list items that might belong to this person, in a separate section")
			asJSON := fs.Bool("json", false, "print the draft payload as JSON: to, subject, body, item_ids, warnings")
			out := fs.String("out", "", "also write the JSON payload to this file")
			return func(ctx *cli.Ctx, args []string) error {
				if len(args) != 1 {
					return errs.Usagef("followup needs exactly one argument: the person (quote names with spaces)")
				}
				return run(ctx, args[0], *incl, *asJSON, *out, fs)
			}
		},
	}
}

func run(ctx *cli.Ctx, ownerArg string, includeAmbiguous, asJSON bool, outPath string, fs *flag.FlagSet) error {
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["out"] && outPath == "" {
		return errs.Usagef("--out needs a file name")
	}
	cfg, err := ctx.Config() // 1. configuration problems are usage errors
	if err != nil {
		return err
	}
	data, err := store.Load(ctx.StorePath) // 2. read-only, no lock
	if err != nil {
		return err
	}

	roster := people.Roster(data.Notes) // 3. who is this?
	lk := people.LookupPerson(ownerArg, roster)
	switch lk.Kind {
	case people.FoundGroup:
		return errs.Invalidf("follow-ups are for one person; '%s' is a group", ownerArg)
	case people.FoundUnassigned:
		return errs.Invalidf("follow-ups are for one person; '%s' is not a person", ownerArg)
	case people.FoundAmbiguous:
		return errs.Ambiguousf("owner '%s' is ambiguous: %s. Use the full name.", ownerArg, strings.Join(lk.Candidates, ", "))
	case people.FoundNone:
		return errs.NotFoundf("no person matches '%s'. Known people: %s.", ownerArg, strings.Join(roster, ", "))
	}
	person := lk.Name
	today := ctx.Clock.Today()

	sel := selectItems(data, person, today) // 4. which items?
	if sel.empty(includeAmbiguous) {
		if asJSON {
			if err := ctx.JSON(nil); err != nil {
				return err
			}
			ctx.Notef("no open items for %s; no draft created", person)
			return nil
		}
		ctx.Printf("No open items for %s; no draft created.\n", person)
		return nil
	}

	to, _, err := deriveAddress(person, cfg) // 5. recipient
	if err != nil {
		return err
	}

	p := Payload{To: to, Subject: subject(len(sel.overdue)), Body: body(person, sel, includeAmbiguous, today), ItemIDs: []int{}, Warnings: []string{}}
	for _, group := range [][]int{ids(sel.overdue), ids(sel.open)} {
		p.ItemIDs = append(p.ItemIDs, group...)
	}
	if includeAmbiguous {
		p.ItemIDs = append(p.ItemIDs, ids(sel.ambiguous)...)
	} else if len(sel.ambiguous) > 0 {
		var idl []string
		for _, id := range sortedIDs(ids(sel.ambiguous)) {
			idl = append(idl, fmt.Sprint(id))
		}
		w := fmt.Sprintf("%d item(s) may also belong to %s (IDs %s); use --include-ambiguous to list them, or 'actiontrack assign' to resolve them",
			len(sel.ambiguous), person, strings.Join(idl, ", "))
		p.Warnings = append(p.Warnings, w)
		ctx.Warnf("%s", w)
	}

	if outPath != "" { // 6. write the file first, so a failure delivers nothing
		var buf strings.Builder
		if err := cli.WriteJSON(&buf, p); err != nil {
			return err
		}
		if err := writeFileAtomic(outPath, []byte(buf.String())); err != nil {
			return err
		}
	}
	if asJSON {
		return ctx.JSON(p)
	}
	ctx.Printf("To: %s\nSubject: %s\n\n%s\n", p.To, p.Subject, p.Body)
	ctx.Infof("nothing was sent. This is a draft payload for review.")
	return nil
}

func ids(items []*model.Item) []int {
	out := make([]int, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}

func sortedIDs(in []int) []int {
	out := append([]int(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// writeFileAtomic writes via a temporary file and a rename, so a reader never
// sees a half-written payload.
func writeFileAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".followup-*.tmp")
	if err != nil {
		return errs.Runtimef("cannot write '%s': %v", path, err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(name)
		return errs.Runtimef("cannot write '%s': %v", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return errs.Runtimef("cannot write '%s': %v", path, err)
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return errs.Runtimef("cannot write '%s': %v", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return errs.Runtimef("cannot write '%s': %v", path, err)
	}
	return nil
}
