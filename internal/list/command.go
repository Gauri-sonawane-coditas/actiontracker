// Package list implements `actiontrack list`: read-only filtering, sorting
// and rendering of stored action items (specs/list).
package list

import (
	"flag"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/datearg"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
	"actiontrack/internal/core/store"
)

// Command returns the `list` subcommand.
func Command() *cli.Command {
	return &cli.Command{
		Name:    "list",
		Summary: "Show stored action items, optionally filtered",
		Usage:   "list [--owner <name>] [--status open|done|overdue] [--due-before <date>] [--all] [--wide] [--json]",
		Examples: []string{
			"actiontrack list",
			"actiontrack list --owner Priya --status overdue",
			"actiontrack list --due-before 2026-12-10 --json",
		},
		Build: func(fs *flag.FlagSet) cli.RunFunc {
			owner := fs.String("owner", "", "only items owned by this person (full name, first name, 'First I.', unassigned, group)")
			status := fs.String("status", "", "only items with this status: open, done or overdue")
			dueBefore := fs.String("due-before", "", "only items due strictly before this date (YYYY-MM-DD, today, tomorrow)")
			all := fs.Bool("all", false, "include orphaned items")
			wide := fs.Bool("wide", false, "do not truncate the Task column")
			asJSON := fs.Bool("json", false, "print all fields as a JSON array")
			return func(ctx *cli.Ctx, args []string) error {
				if len(args) > 0 {
					return errs.Usagef("list takes no arguments (got '%s')", args[0])
				}
				return run(ctx, *owner, *status, *dueBefore, *all, *wide, *asJSON, fs)
			}
		},
	}
}

func run(ctx *cli.Ctx, owner, status, dueBefore string, all, wide, asJSON bool, fs *flag.FlagSet) error {
	today := ctx.Clock.Today()
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if set["status"] {
		switch status {
		case "open", "done", "overdue":
		default:
			return errs.Usagef("invalid status '%s'; use open, done or overdue", status)
		}
	}
	var before model.Date
	if set["due-before"] {
		d, err := datearg.Parse("--due-before", dueBefore, today)
		if err != nil {
			return err
		}
		before = d
	}
	if set["owner"] && owner == "" {
		return errs.Usagef("--owner needs a name")
	}

	data, err := store.Load(ctx.StorePath) // read-only: no lock (SP-LST-02)
	if err != nil {
		return err
	}
	var base []*model.Item
	for i := range data.Items {
		it := &data.Items[i]
		if it.Orphaned && !all {
			continue
		}
		base = append(base, it)
	}

	var match func(*model.Item) bool
	if set["owner"] {
		match = ownerMatcher(owner)
		any := false
		for _, it := range base {
			if match(it) {
				any = true
				break
			}
		}
		if !any {
			ctx.Notef("no action items match owner '%s'", owner)
		}
	}

	var out []*model.Item
	for _, it := range base {
		if match != nil && !match(it) {
			continue
		}
		if set["status"] && string(it.Status(today)) != status {
			continue
		}
		if set["due-before"] && (it.Due.Date.Empty() || !it.Due.Date.Before(before)) {
			continue
		}
		out = append(out, it)
	}
	sortItems(out, today)

	if len(data.Items) == 0 {
		ctx.Notef("no items stored; run 'actiontrack ingest <folder>' first")
	}
	if asJSON {
		js := make([]jsonItem, 0, len(out))
		for _, it := range out {
			js = append(js, toJSON(it, today))
		}
		return ctx.JSON(js)
	}
	if len(out) == 0 {
		ctx.Printf("No action items match.\n")
		return nil
	}
	w := 80
	if tw := ctx.TermWidth(); tw > 0 {
		w = tw
	}
	renderTable(ctx.Stdout, out, today, w, wide)
	return nil
}
