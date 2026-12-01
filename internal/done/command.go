// Package done implements the manual overrides: `actiontrack done <id>…`
// and `actiontrack assign <id> <name>` (specs/done). Both are sticky across
// later ingests.
package done

import (
	"flag"
	"fmt"
	"strconv"
	"strings"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
	"actiontrack/internal/core/people"
	"actiontrack/internal/core/store"
)

// parseID validates an item ID: digits only, at least 1, fits 64 bits
// (SP-DON-02).
func parseID(s string) (int, error) {
	ok := s != ""
	for _, r := range s {
		if r < '0' || r > '9' {
			ok = false
		}
	}
	if ok {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n >= 1 && n <= int64(^uint(0)>>1) {
			return int(n), nil
		}
	}
	return 0, errs.Usagef("invalid ID '%s'; IDs are positive whole numbers", s)
}

func notFoundMsg(id int) string {
	return fmt.Sprintf("no action item with ID %d. Run 'actiontrack list' to see IDs.", id)
}

// DoneCommand returns the `done` subcommand.
func DoneCommand() *cli.Command {
	return &cli.Command{
		Name:     "done",
		Summary:  "Mark one or more action items as completed",
		Usage:    "done <id> [<id> ...]",
		Examples: []string{"actiontrack done 12", "actiontrack done 3 7 9"},
		Build: func(fs *flag.FlagSet) cli.RunFunc {
			return func(ctx *cli.Ctx, args []string) error { return runDone(ctx, args) }
		},
	}
}

// AssignCommand returns the `assign` subcommand.
func AssignCommand() *cli.Command {
	return &cli.Command{
		Name:     "assign",
		Summary:  "Set an item's owner by hand (resolves ambiguous or unassigned owners)",
		Usage:    "assign <id> <name>",
		Examples: []string{`actiontrack assign 12 "Rahul Mehta"`, "actiontrack assign 12 Karan"},
		Build: func(fs *flag.FlagSet) cli.RunFunc {
			return func(ctx *cli.Ctx, args []string) error { return runAssign(ctx, args) }
		},
	}
}

// openForWrite takes the lock (only when a store exists, so a missing store is
// never created by a command that cannot change anything) and loads it.
func openForWrite(ctx *cli.Ctx) (*model.Data, func(), error) {
	release := func() {}
	if store.Exists(ctx.StorePath) {
		r, err := store.Lock(ctx.StorePath)
		if err != nil {
			return nil, nil, err
		}
		release = r
	}
	data, err := store.Load(ctx.StorePath)
	if err != nil {
		release()
		return nil, nil, err
	}
	return data, release, nil
}

func runDone(ctx *cli.Ctx, args []string) error {
	if len(args) == 0 {
		return errs.Usagef("done needs at least one item ID")
	}
	var ids []int
	seen := map[int]bool{}
	for _, a := range args { // validate everything before touching anything
		id, err := parseID(a)
		if err != nil {
			return err
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	data, release, err := openForWrite(ctx)
	if err != nil {
		return err
	}
	defer release()

	today, now := ctx.Clock.Today(), ctx.Clock.Now()
	var outLines, errLines, warnLines []string
	missing, changed := 0, 0
	for _, id := range ids {
		it := data.Item(id)
		switch {
		case it == nil:
			errLines = append(errLines, "error: "+notFoundMsg(id))
			missing++
		case it.State == model.StateDone:
			outLines = append(outLines, fmt.Sprintf("#%d already done", id))
		default:
			if it.Orphaned {
				warnLines = append(warnLines, fmt.Sprintf("warning: item #%d is orphaned (its source text no longer exists in the notes)", id))
			}
			it.Overrides.Done = &model.DoneOverride{Date: today}
			it.State = model.StateDone
			it.Completion = &model.Completion{Source: "cli", Date: today}
			it.Updated = now
			changed++
			outLines = append(outLines, fmt.Sprintf("#%d marked done: %s", id, it.Description))
		}
	}
	if changed > 0 { // one atomic save for the whole invocation; no output if it fails
		if _, err := store.Save(ctx.StorePath, data); err != nil {
			return err
		}
	}
	for _, l := range warnLines {
		fmt.Fprintln(ctx.Stderr, l)
	}
	for _, l := range outLines {
		ctx.Printf("%s\n", l)
	}
	if missing == 1 && len(ids) == 1 {
		return errs.NotFoundf("%s", notFoundMsg(ids[0]))
	}
	for _, l := range errLines {
		fmt.Fprintln(ctx.Stderr, l)
	}
	if missing > 0 {
		return errs.Silent(errs.NotFound)
	}
	return nil
}

func runAssign(ctx *cli.Ctx, args []string) error {
	if len(args) < 2 {
		return errs.Usagef("assign needs an item ID and a person's name")
	}
	id, err := parseID(args[0])
	if err != nil {
		return err
	}
	name := strings.TrimSpace(strings.Join(args[1:], " "))
	data, release, err := openForWrite(ctx)
	if err != nil {
		return err
	}
	defer release()

	roster := people.Roster(data.Notes)
	lk := people.LookupPerson(name, roster)
	switch lk.Kind {
	case people.FoundGroup, people.FoundUnassigned:
		return errs.Invalidf("cannot assign an item to '%s'; give a person's name", name)
	case people.FoundAmbiguous:
		return errs.Ambiguousf("'%s' is ambiguous: %s. Use the full name.", name, strings.Join(lk.Candidates, ", "))
	case people.FoundNone:
		return errs.NotFoundf("no person matches '%s'. Known people: %s.", name, strings.Join(roster, ", "))
	}
	it := data.Item(id)
	if it == nil {
		return errs.NotFoundf("%s", notFoundMsg(id))
	}
	if it.Owner.Kind == model.OwnerKindPerson && len(it.Owner.Names) == 1 && it.Owner.Names[0] == lk.Name {
		ctx.Printf("#%d already assigned to %s\n", id, lk.Name)
		return nil
	}
	it.Overrides.Owner = &model.OwnerOverride{Name: lk.Name, Date: ctx.Clock.Today()}
	it.Owner = model.Owner{Kind: model.OwnerKindPerson, Text: lk.Name, Names: []string{lk.Name}}
	it.Flags = it.Flags.Without(model.FlagOwnerAmbiguous, model.FlagOwnerUnknown, model.FlagOwnerInferredFromRoster)
	it.Updated = ctx.Clock.Now()
	if _, err := store.Save(ctx.StorePath, data); err != nil {
		return err
	}
	ctx.Printf("#%d assigned to %s: %s\n", id, lk.Name, it.Description)
	return nil
}
