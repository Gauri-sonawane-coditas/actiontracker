package list

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"actiontrack/internal/core/model"
)

// markers returns the Flags column text for an item (SP-LST-10, CL-21).
func markers(it *model.Item) string {
	var out []string
	switch {
	case it.Flags.Has(model.FlagOwnerAmbiguous):
		out = append(out, "owner?")
	case it.Flags.Has(model.FlagOwnerUnknown):
		out = append(out, "owner!")
	}
	switch {
	case it.Flags.HasAny(model.FlagDateUnresolved, model.FlagDateInvalid):
		out = append(out, "date?")
	case it.Flags.HasAny(model.FlagDateInferred, model.FlagDateAmbiguous, model.FlagDateApproximate, model.FlagDateConflict):
		out = append(out, "date~")
	}
	if it.Orphaned {
		out = append(out, "orphaned")
	}
	return strings.Join(out, " ")
}

// source describes the item's latest occurrence: "<date> <file>".
func source(it *model.Item) string {
	g := it.Governing()
	if g == nil {
		return ""
	}
	d := "unknown"
	if !g.Meeting.Date.Empty() {
		d = string(g.Meeting.Date)
	}
	return d + " " + filepath.Base(g.File)
}

var header = []string{"ID", "Status", "Owner", "Task", "Due", "Source", "Flags"}

func rowFor(it *model.Item, today model.Date) []string {
	due := "-"
	if !it.Due.Date.Empty() {
		due = string(it.Due.Date)
	}
	return []string{
		fmt.Sprint(it.ID), string(it.Status(today)), it.Owner.Display(), it.Description, due, source(it), markers(it),
	}
}

func width(s string) int { return utf8.RuneCountInString(s) }

// truncate shortens s to at most w characters, ending with "…" when cut. It
// works on characters so multi-byte text is never split.
func truncate(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w <= 1 {
		return "…"
	}
	return string(r[:w-1]) + "…"
}

// renderTable prints the items as a table (SP-LST-09, SP-LST-11). total is
// the available width (80 when stdout is not a terminal); wide disables
// truncation of the Task column.
func renderTable(w io.Writer, items []*model.Item, today model.Date, total int, wide bool) {
	rows := make([][]string, 0, len(items)+1)
	rows = append(rows, header)
	for _, it := range items {
		rows = append(rows, rowFor(it, today))
	}
	widths := make([]int, len(header))
	for _, r := range rows {
		for i, c := range r {
			if n := width(c); n > widths[i] {
				widths[i] = n
			}
		}
	}
	if !wide {
		other := 0
		for i, n := range widths {
			if i != 3 {
				other += n
			}
		}
		avail := total - other - 2*(len(header)-1)
		if avail < 20 {
			avail = 20
		}
		if widths[3] > avail {
			widths[3] = avail
		}
	}
	for _, r := range rows {
		var sb strings.Builder
		for i, c := range r {
			if i == 3 {
				c = truncate(c, widths[3])
			}
			sb.WriteString(c)
			if i < len(r)-1 {
				sb.WriteString(strings.Repeat(" ", widths[i]-width(c)+2))
			}
		}
		fmt.Fprintln(w, strings.TrimRight(sb.String(), " "))
	}
}
