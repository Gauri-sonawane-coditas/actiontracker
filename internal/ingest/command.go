// Package ingest implements `actiontrack ingest <folder>`: folder scan, file
// gate, Markdown parsing, date and owner resolution, duplicate merging and
// the ingest report (specs/ingest).
package ingest

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/store"
)

// ParseHook is a test seam called before each file is parsed (used to inject
// a panic and verify per-file isolation, TC-ING-020).
var ParseHook func(path string)

// FileResult is the per-file line of the report.
type FileResult struct {
	Path     string   `json:"path"`
	Status   string   `json:"status"` // ingested, skipped, ignored
	Reason   string   `json:"reason"`
	Items    int      `json:"items"`
	Warnings []string `json:"warnings"`
}

// Summary holds the report totals.
type Summary struct {
	FilesScanned   int     `json:"files_scanned"`
	FilesIngested  int     `json:"files_ingested"`
	FilesSkipped   int     `json:"files_skipped"`
	ItemsNew       int     `json:"items_new"`
	ItemsUpdated   int     `json:"items_updated"`
	ItemsUnchanged int     `json:"items_unchanged"`
	ItemsMerged    int     `json:"items_merged"`
	Flagged        Flagged `json:"flagged"`
}

// Report is the full ingest report.
type Report struct {
	Files    []FileResult `json:"files"`
	Summary  Summary      `json:"summary"`
	Orphaned []OrphanInfo `json:"orphaned"`
	Warnings []string     `json:"warnings"`
}

// Command returns the `ingest` subcommand.
func Command() *cli.Command {
	return &cli.Command{
		Name:     "ingest",
		Summary:  "Read every .md meeting note in a folder and extract action items",
		Usage:    "ingest <folder> [--json]",
		Examples: []string{"actiontrack ingest ./notes", "actiontrack ingest ./notes --json", "actiontrack ingest ./notes --verbose"},
		Build: func(fs *flag.FlagSet) cli.RunFunc {
			asJSON := fs.Bool("json", false, "print the report as one JSON document")
			return func(ctx *cli.Ctx, args []string) error { return run(ctx, args, *asJSON) }
		},
	}
}

func run(ctx *cli.Ctx, args []string, asJSON bool) error {
	if len(args) != 1 {
		return errs.Usagef("ingest needs exactly one argument: the folder to read")
	}
	cfg, err := ctx.Config()
	if err != nil {
		return err
	}
	dir, cands, ignored, err := discover(args[0])
	if err != nil {
		return err
	}
	rep := &Report{Files: []FileResult{}, Orphaned: []OrphanInfo{}, Warnings: []string{}}
	if ctx.Verbose {
		for _, ig := range ignored {
			ctx.Tracef("%s: ignored (%s)", ig.name, ig.reason)
		}
	}
	if len(cands) == 0 { // not an error; the store is untouched (SP-ING-02)
		if asJSON {
			return ctx.JSON(rep)
		}
		ctx.Printf("0 files scanned\n")
		return nil
	}

	release, err := store.Lock(ctx.StorePath)
	if err != nil {
		return err
	}
	defer release()
	data, err := store.Load(ctx.StorePath)
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, n := range data.Notes {
		known[n.Path] = true
	}

	var parsed []*ParsedNote
	for _, path := range cands {
		fr := FileResult{Path: path, Warnings: []string{}}
		content, reason := gate(path, cfg.IngestMaxFileBytes)
		var pn *ParsedNote
		if reason == "" {
			pn, reason = safeParse(path, content, ctx.Verbose)
		}
		if reason != "" {
			fr.Status, fr.Reason = "skipped", reason
			if known[path] {
				fr.Warnings = append(fr.Warnings, "previously ingested; stored items retained")
			}
		} else {
			fr.Status, fr.Items = "ingested", len(pn.Occs)
			fr.Warnings = append(fr.Warnings, pn.Record.Warnings...)
			parsed = append(parsed, pn)
			for _, tl := range pn.Trace {
				ctx.Tracef("%s", tl)
			}
		}
		rep.Files = append(rep.Files, fr)
	}

	var tracer func(string)
	if ctx.Verbose {
		tracer = func(s string) { ctx.Tracef("%s", s) }
	}
	rb := Rebuild(data, parsed, ctx.Clock.Now(), tracer)
	if _, err := store.Save(ctx.StorePath, data); err != nil {
		return err // no success report after a failed save (SP-ING-06)
	}

	for i := range rep.Files {
		if w := rb.FileWarnings[rep.Files[i].Path]; len(w) > 0 {
			rep.Files[i].Warnings = append(rep.Files[i].Warnings, w...)
		}
	}
	rep.Orphaned = append(rep.Orphaned, rb.Orphaned...)
	rep.Warnings = append(rep.Warnings, rb.Warnings...)
	rep.Summary = Summary{
		FilesScanned: len(cands), ItemsNew: rb.New, ItemsUpdated: rb.Updated,
		ItemsUnchanged: rb.Unchanged, ItemsMerged: rb.Merged, Flagged: rb.Flagged,
	}
	for _, f := range rep.Files {
		if f.Status == "ingested" {
			rep.Summary.FilesIngested++
		} else {
			rep.Summary.FilesSkipped++
		}
	}
	if asJSON {
		return ctx.JSON(rep)
	}
	for _, f := range rep.Files {
		for _, w := range f.Warnings {
			ctx.Warnf("%s: %s", filepath.Base(f.Path), w)
		}
	}
	for _, w := range rep.Warnings {
		ctx.Warnf("%s", w)
	}
	printReport(ctx.Stdout, dir, rep, ctx.Verbose, ignored)
	return nil
}

// safeParse parses one file, converting a panic into a skip reason so one
// broken file never aborts the run (SP-ING-05).
func safeParse(path string, content []byte, trace bool) (pn *ParsedNote, reason string) {
	defer func() {
		if r := recover(); r != nil {
			pn, reason = nil, fmt.Sprintf("internal error: %v", r)
		}
	}()
	if ParseHook != nil {
		ParseHook(path)
	}
	return ParseNote(path, content, trace), ""
}

// printReport writes the human report to w (SP-ING-32). Per-file warnings are
// shown indented with a "!" so that stdout carries no "warning:" lines (those
// go to stderr).
func printReport(w io.Writer, dir string, rep *Report, verbose bool, ignored []ignoredEntry) {
	width := 0
	for _, f := range rep.Files {
		if n := len(filepath.Base(f.Path)); n > width {
			width = n
		}
	}
	if verbose {
		for _, ig := range ignored {
			if len(ig.name) > width {
				width = len(ig.name)
			}
		}
	}
	for _, f := range rep.Files {
		detail := f.Reason
		if f.Status == "ingested" {
			detail = fmt.Sprintf("%d items", f.Items)
			if f.Items == 1 {
				detail = "1 item"
			}
		}
		fmt.Fprintf(w, "%-*s  %-8s  %s\n", width, filepath.Base(f.Path), f.Status, detail)
		for _, wn := range f.Warnings {
			fmt.Fprintf(w, "    ! %s\n", wn)
		}
	}
	if verbose {
		for _, ig := range ignored {
			fmt.Fprintf(w, "%-*s  %-8s  %s\n", width, ig.name, "ignored", ig.reason)
		}
	}
	s := rep.Summary
	fmt.Fprintf(w, "\nFiles: %d scanned, %d ingested, %d skipped\n", s.FilesScanned, s.FilesIngested, s.FilesSkipped)
	fmt.Fprintf(w, "Items: %d new, %d updated, %d unchanged, %d merged\n", s.ItemsNew, s.ItemsUpdated, s.ItemsUnchanged, s.ItemsMerged)
	fmt.Fprintf(w, "Flagged: %d ambiguous owner, %d unassigned, %d inferred date, %d unresolved date\n",
		s.Flagged.AmbiguousOwner, s.Flagged.Unassigned, s.Flagged.InferredDate, s.Flagged.UnresolvedDate)
	if len(rep.Orphaned) > 0 {
		fmt.Fprintf(w, "Orphaned (no longer in the notes):\n")
		for _, o := range rep.Orphaned {
			fmt.Fprintf(w, "  #%d %s\n", o.ID, o.Description)
		}
	}
}
