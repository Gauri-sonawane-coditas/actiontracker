package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"actiontrack/internal/core/model"
)

// ParsedNote is the result of parsing one file.
type ParsedNote struct {
	Record model.NoteRecord
	Occs   []model.Occurrence
	Trace  []string // "<file>:<line>: <decision>" lines, only when requested
}

var (
	meetingTitleRe = regexp.MustCompile(`(?i)^#\s*Meeting:\s*(.+?)\s*$`)
	h1Re           = regexp.MustCompile(`^#\s+(.+?)\s*$`)
	dateLineRe     = regexp.MustCompile(`(?i)^\s*(?:#+\s*)?(?:\*\*)?date(?:\*\*)?\s*:\s*(?:\*\*)?\s*(.+?)\s*$`)
	attLineRe      = regexp.MustCompile(`(?i)^\s*(?:#+\s*)?(?:\*\*)?attendees(?:\*\*)?\s*:\s*(?:\*\*)?\s*(.*?)\s*$`)
	fileDateRe     = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})(?:[-_ .]|$)`)
	taskRe         = regexp.MustCompile(`^\s*[-*+]\s\[([ xX])\](?:\s+(.*))?$`)
	actionRe       = regexp.MustCompile(`(?i)^\s*ACTION:\s*(.*)$`)
	sepRowRe       = regexp.MustCompile(`^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?$`)
)

// headerWindow is how many lines (after front matter) are searched for the
// Date and Attendees lines (CL-05).
const headerWindow = 20

// ParseNote parses one file's bytes (SP-ING-07..23). path is the canonical
// path stored in the note record; wantTrace enables decision tracing.
func ParseNote(path string, data []byte, wantTrace bool) *ParsedNote {
	pn := &ParsedNote{}
	base := filepath.Base(path)
	trace := func(line int, format string, a ...any) {
		if wantTrace {
			pn.Trace = append(pn.Trace, fmt.Sprintf("%s:%d: %s", base, line, fmt.Sprintf(format, a...)))
		}
	}
	sum := sha256.Sum256(data)
	rec := model.NoteRecord{Path: path, Hash: hex.EncodeToString(sum[:]), Attendees: []string{}, Warnings: []string{}}
	warn := func(format string, a ...any) { rec.Warnings = append(rec.Warnings, fmt.Sprintf(format, a...)) }

	// SP-ING-07 pre-processing
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	// SP-ING-08 front matter
	fmEnd := 0
	var fm fmData
	fmOK := false
	if len(lines) > 0 && strings.TrimRight(lines[0], " \t") == "---" {
		for j := 1; j < len(lines); j++ {
			if strings.TrimRight(lines[j], " \t") == "---" {
				fmEnd = j + 1
				var err error
				fm, err = parseFrontMatter(lines[1:j])
				if err != nil {
					warn("front matter is not valid YAML; using heading-style parsing")
					fm = fmData{}
				} else {
					fmOK = true
				}
				break
			}
		}
	}
	_ = fmOK
	infos := scanRegions(lines, fmEnd)

	// SP-ING-09 title
	title := ""
	if fm.hasTitle && strings.TrimSpace(fm.title) != "" {
		title = strings.TrimSpace(fm.title)
	}
	if title == "" {
		for i := fmEnd; i < len(lines); i++ {
			if infos[i].excluded == "" {
				if m := meetingTitleRe.FindStringSubmatch(infos[i].eff); m != nil {
					title = m[1]
					break
				}
			}
		}
	}
	if title == "" {
		for i := fmEnd; i < len(lines); i++ {
			if infos[i].excluded == "" {
				if m := h1Re.FindStringSubmatch(infos[i].eff); m != nil {
					title = m[1]
					break
				}
			}
		}
	}
	if title == "" {
		title = strings.TrimSuffix(base, filepath.Ext(base))
		warn("no title found; using file name")
	}
	rec.Title = title

	// window for Date: / Attendees: lines
	winEnd := fmEnd + headerWindow
	if winEnd > len(lines) {
		winEnd = len(lines)
	}
	headerLines := func(re *regexp.Regexp) (vals []string) {
		for i := fmEnd; i < winEnd; i++ {
			if infos[i].excluded != "" {
				continue
			}
			if m := re.FindStringSubmatch(infos[i].eff); m != nil {
				vals = append(vals, m[1])
			}
		}
		return vals
	}

	// SP-ING-10 / SP-ING-11 meeting date
	var cands []string
	if fm.hasDate {
		cands = append(cands, fm.date)
	}
	cands = append(cands, headerLines(dateLineRe)...)
	var headerDate model.Date
	for _, c := range cands {
		if d, ok := parseMeetingDate(c, warn); ok {
			headerDate = d
			break
		}
	}
	fnameDate := model.Date("")
	if m := fileDateRe.FindStringSubmatch(base); m != nil {
		if d, ok := model.ParseDate(m[1]); ok {
			fnameDate = d
		}
	}
	switch {
	case headerDate != "":
		rec.Date = headerDate
		if fnameDate != "" && fnameDate != headerDate {
			warn("file name date %s differs from header date %s; using header", fnameDate, headerDate)
		}
	case fnameDate != "":
		rec.Date = fnameDate
		rec.DateFlags = rec.DateFlags.Add(model.FlagMeetingDateInferred)
		shown := "missing"
		if len(cands) > 0 {
			shown = fmt.Sprintf("unparseable ('%s')", cands[0])
		}
		warn("meeting date %s; inferred %s from file name", shown, fnameDate)
	default:
		rec.DateFlags = rec.DateFlags.Add(model.FlagMeetingDateUnknown)
		warn("no meeting date found")
	}

	// SP-ING-12 attendees
	var atts []string
	if fm.hasAttendees {
		atts = fm.attendees
	} else if vals := headerLines(attLineRe); len(vals) > 0 {
		atts = strings.Split(vals[0], ",")
	}
	for _, a := range atts {
		if a = strings.TrimSpace(a); a != "" {
			rec.Attendees = append(rec.Attendees, a)
		}
	}
	if len(rec.Attendees) == 0 {
		warn("no attendees listed")
	}

	st := dKnown
	switch {
	case rec.DateFlags.Has(model.FlagMeetingDateUnknown):
		st = dUnknown
	case rec.DateFlags.Has(model.FlagMeetingDateInferred):
		st = dInferred
	}
	meeting := model.Meeting{Title: rec.Title, Date: rec.Date, Flags: rec.DateFlags}

	for i := 0; i < fmEnd; i++ {
		trace(i+1, "excluded (front matter)")
	}

	// SP-ING-15..20 detection
	var cols map[string]int
	tableActive := false
	for i := fmEnd; i < len(lines); i++ {
		ln := i + 1
		info := infos[i]
		if info.excluded != "" {
			trace(ln, "excluded (%s)", info.excluded)
			tableActive = false
			continue
		}
		eff := info.eff
		t := strings.TrimSpace(eff)
		if strings.HasPrefix(t, "|") {
			if tableActive {
				if sepRowRe.MatchString(t) {
					continue
				}
				cells := splitRow(t)
				occ, rule, ok := tableOccurrence(cols, cells, lines[i], path, ln, meeting, st, warn)
				if !ok {
					trace(ln, "table row ignored")
					continue
				}
				trace(ln, "action item (table_row)")
				traceDue(trace, ln, occ, rule)
				pn.Occs = append(pn.Occs, occ)
				continue
			}
			if i+1 < len(lines) && infos[i+1].excluded == "" && sepRowRe.MatchString(strings.TrimSpace(infos[i+1].eff)) {
				c := map[string]int{}
				for idx, h := range splitRow(t) {
					c[strings.ToLower(strings.TrimSpace(h))] = idx
				}
				_, hasOwner := c["owner"]
				_, hasAction := c["action"]
				_, hasTask := c["task"]
				if hasOwner && (hasAction || hasTask) {
					cols, tableActive = c, true
					trace(ln, "table header (action table)")
					continue
				}
			}
			trace(ln, "not an action item (table)")
			continue
		}
		tableActive = false
		if m := taskRe.FindStringSubmatch(eff); m != nil {
			body := strings.TrimSpace(m[2])
			if body == "" {
				warn("line %d: empty checklist item ignored", ln)
				trace(ln, "not an action item (empty checklist item)")
				continue
			}
			trace(ln, "action item (task)")
			occ, rule := buildOccurrence(path, ln, lines[i], model.KindTask, m[1] != " ", body, meeting, st)
			traceDue(trace, ln, occ, rule)
			pn.Occs = append(pn.Occs, occ)
			continue
		}
		if m := actionRe.FindStringSubmatch(eff); m != nil {
			body := strings.TrimSpace(m[1])
			if body == "" {
				warn("line %d: empty ACTION line ignored", ln)
				trace(ln, "not an action item (empty ACTION line)")
				continue
			}
			trace(ln, "action item (action_line)")
			occ, rule := buildOccurrence(path, ln, lines[i], model.KindAction, false, body, meeting, st)
			traceDue(trace, ln, occ, rule)
			pn.Occs = append(pn.Occs, occ)
			continue
		}
		trace(ln, "not an action item")
	}
	pn.Record = rec
	return pn
}

// parseMeetingDate parses a header date value (SP-ING-10): ISO, "D Month
// YYYY", "Weekday, D Month YYYY" or "Month D, YYYY". The year is required.
func parseMeetingDate(s string, warn func(string, ...any)) (model.Date, bool) {
	e, ok := parseExpr(s)
	if !ok || (e.kind != kISO && e.kind != kDayMonth) || e.year == 0 {
		return "", false
	}
	d, ok := model.MakeDate(e.year, e.month, e.day)
	if !ok {
		return "", false
	}
	if e.kind == kDayMonth && e.weekday >= 0 && int(d.Weekday()) != e.weekday {
		warn("weekday '%s' does not match %s", time.Weekday(e.weekday), d)
	}
	return d, true
}

func splitRow(t string) []string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	parts := strings.Split(t, "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func cell(cols map[string]int, cells []string, names ...string) (string, bool) {
	for _, n := range names {
		if i, ok := cols[n]; ok {
			if i < len(cells) {
				return cells[i], true
			}
			return "", true
		}
	}
	return "", false
}

// tableOccurrence builds an occurrence from an action-table row (SP-ING-17).
func tableOccurrence(cols map[string]int, cells []string, raw, path string, ln int, meeting model.Meeting, st dstate, warn func(string, ...any)) (model.Occurrence, string, bool) {
	owner, _ := cell(cols, cells, "owner")
	action, _ := cell(cols, cells, "action", "task")
	if strings.TrimSpace(action) == "" {
		warn("line %d: table row without an action ignored", ln)
		return model.Occurrence{}, "", false
	}
	checked := false
	if s, ok := cell(cols, cells, "status"); ok {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "done", "x", "[x]", "complete", "completed":
			checked = true
		}
	}
	occ := model.Occurrence{
		File: path, Line: ln, Raw: raw, Kind: model.KindTable, Checked: checked,
		OwnerText: strings.TrimSpace(owner), Meeting: meeting,
	}
	if dueCell, has := cell(cols, cells, "due"); has {
		occ.Description = strings.TrimSpace(action)
		if dc := strings.TrimSpace(dueCell); dc != "" {
			occ.DueText = dc
			if e, ok := parseExpr(dc); ok {
				d, fl, rule := e.resolve(meeting.Date, st)
				occ.Due = model.Due{Date: d, RawText: dc, Flags: fl}
				return occ, rule, true
			}
			occ.Due = model.Due{RawText: dc, Flags: model.NewFlags(model.FlagDateUnresolved)}
			return occ, "unrecognised due cell", true
		}
		return occ, "", true
	}
	rule := applyDue(&occ, strings.TrimSpace(action), meeting, st)
	return occ, rule, true
}

// buildOccurrence splits a task or ACTION line into owner, due phrase and
// description and resolves the due date (SP-ING-19..23).
func buildOccurrence(path string, ln int, raw, kind string, checked bool, body string, meeting model.Meeting, st dstate) (model.Occurrence, string) {
	owner, collab, rest, _ := splitOwner(body)
	occ := model.Occurrence{
		File: path, Line: ln, Raw: raw, Kind: kind, Checked: checked,
		OwnerText: owner, CollaboratorText: collab, Meeting: meeting,
	}
	rule := applyDue(&occ, rest, meeting, st)
	return occ, rule
}

// applyDue extracts the due phrase from rest, resolves it, and sets the
// occurrence's description and due fields.
func applyDue(occ *model.Occurrence, rest string, meeting model.Meeting, st dstate) string {
	due := extractDue(rest)
	occ.Description = cleanDescription(rest, due)
	if !due.found {
		return ""
	}
	occ.DueText = due.text
	if !due.hasExpr {
		occ.Due = model.Due{RawText: due.text, Flags: model.NewFlags(model.FlagDateUnresolved)} // DR-15
		return "DR-15"
	}
	d, fl, rule := due.expr.resolve(meeting.Date, st)
	occ.Due = model.Due{Date: d, RawText: due.text, Flags: fl}
	return rule
}

func traceDue(trace func(int, string, ...any), ln int, occ model.Occurrence, rule string) {
	if occ.DueText == "" {
		trace(ln, "due: none")
		return
	}
	got := "no date"
	if occ.Due.Date != "" {
		got = string(occ.Due.Date)
	}
	trace(ln, "due: '%s' -> %s (%s) flags=%v", occ.DueText, got, rule, []model.Flag(occ.Due.Flags))
}
