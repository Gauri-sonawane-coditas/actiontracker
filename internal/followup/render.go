package followup

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"actiontrack/internal/core/model"
)

const (
	introLine   = "Here is a summary of your action items from recent meetings."
	confirmHead = "Please confirm whether these are yours"
	closingLine = "Could you reply with a quick status update on each?"
)

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

// itemLine renders one item (SP-FUP-07). person is the recipient; ambiguous
// marks the "please confirm" section.
func itemLine(it *model.Item, person string, today model.Date, ambiguous bool) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "  • #%d %s", it.ID, upperFirst(it.Description))
	if it.Owner.Kind == model.OwnerKindPerson && len(it.Owner.Names) > 1 {
		var others []string
		for _, n := range it.Owner.Names {
			if n != person {
				others = append(others, n)
			}
		}
		fmt.Fprintf(&sb, " (with %s)", strings.Join(others, ", "))
	}
	if ambiguous {
		var others []string
		for _, n := range it.Owner.Candidates {
			if n != person {
				others = append(others, n)
			}
		}
		fmt.Fprintf(&sb, " (could also be %s)", strings.Join(others, ", "))
	}
	sb.WriteString(": ")
	if it.Due.Date.Empty() {
		sb.WriteString("no due date")
	} else {
		fmt.Fprintf(&sb, "due %s", it.Due.Date)
		if it.Due.Flags.HasAny(model.FlagDateInferred, model.FlagDateAmbiguous, model.FlagDateApproximate, model.FlagDateConflict) ||
			it.Flags.HasAny(model.FlagDateInferred, model.FlagDateAmbiguous, model.FlagDateApproximate, model.FlagDateConflict) {
			sb.WriteString(" (approx.)")
		}
		if it.Status(today) == model.StatusOverdue {
			n := today.DaysSince(it.Due.Date)
			if n == 1 {
				sb.WriteString(" (1 day overdue)")
			} else {
				fmt.Fprintf(&sb, " (%d days overdue)", n)
			}
		}
	}
	title, date := "", "date unknown"
	if g := it.Governing(); g != nil {
		title = g.Meeting.Title
		if !g.Meeting.Date.Empty() {
			date = string(g.Meeting.Date)
		}
	}
	fmt.Fprintf(&sb, ", %s, %s", title, date)
	return sb.String()
}

// subject builds the subject line (SP-FUP-08): n counts the Overdue section.
func subject(overdue int) string {
	if overdue > 0 {
		return fmt.Sprintf("Follow-up: your open action items (%d overdue)", overdue)
	}
	return "Follow-up: your open action items"
}

// body builds the plain-text body (SP-FUP-09). It contains only the greeting,
// the item lines and fixed text, never any note content.
func body(person string, s selection, includeAmbiguous bool, today model.Date) string {
	first := strings.Fields(person)[0]
	lines := []string{fmt.Sprintf("Hi %s,", first), "", introLine, ""}
	section := func(head string, items []*model.Item, ambiguous bool) {
		if len(items) == 0 {
			return
		}
		lines = append(lines, head)
		for _, it := range items {
			lines = append(lines, itemLine(it, person, today, ambiguous))
		}
		lines = append(lines, "")
	}
	section("Overdue", s.overdue, false)
	section("Open", s.open, false)
	if includeAmbiguous {
		section(confirmHead, s.ambiguous, true)
	}
	lines = append(lines, closingLine, "", "Thanks")
	return strings.Join(lines, "\n")
}
