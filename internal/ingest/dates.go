package ingest

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"actiontrack/internal/core/model"
)

// dstate says how trustworthy the meeting date D is (SP-ING-24 DR-16/17).
type dstate int

const (
	dKnown dstate = iota
	dInferred
	dUnknown
)

type exprKind int

const (
	kISO exprKind = iota
	kDayMonth
	kWeekday
	kNextWeekday
	kToday
	kTomorrow
	kEndOfWeek
	kEndOfNextWeek
	kEndOfMonth
	kEndOfNamedMonth
	kMidMonth
)

// expr is a parsed date expression (SP-ING-24 grammar).
type expr struct {
	kind    exprKind
	year    int // 0 = not given
	month   time.Month
	day     int
	weekday int // time.Weekday, -1 = none
}

var monthNames = map[string]time.Month{
	"january": 1, "jan": 1, "february": 2, "feb": 2, "march": 3, "mar": 3, "april": 4, "apr": 4,
	"may": 5, "june": 6, "jun": 6, "july": 7, "jul": 7, "august": 8, "aug": 8,
	"september": 9, "sept": 9, "sep": 9, "october": 10, "oct": 10, "november": 11, "nov": 11,
	"december": 12, "dec": 12,
}

var weekdayNames = map[string]time.Weekday{
	"monday": 1, "mon": 1, "tuesday": 2, "tues": 2, "tue": 2, "wednesday": 3, "wed": 3,
	"thursday": 4, "thurs": 4, "thur": 4, "thu": 4, "friday": 5, "fri": 5,
	"saturday": 6, "sat": 6, "sunday": 0, "sun": 0,
}

const (
	monAlt = `january|february|march|april|may|june|july|august|september|october|november|december|jan|feb|mar|apr|jun|jul|aug|sept|sep|oct|nov|dec`
	wdAlt  = `monday|tuesday|wednesday|thursday|friday|saturday|sunday|tues|thurs|thur|mon|tue|wed|thu|fri|sat|sun`
)

var (
	isoRe      = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	dmRe       = regexp.MustCompile(`^(?:(` + wdAlt + `),?\s+)?(\d{1,2})(?:st|nd|rd|th)?\s+(` + monAlt + `)(?:,?\s+(\d{4}))?$`)
	mdRe       = regexp.MustCompile(`^(?:(` + wdAlt + `),?\s+)?(` + monAlt + `)\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(\d{4}))?$`)
	wdRe       = regexp.MustCompile(`^(` + wdAlt + `)$`)
	nextWdRe   = regexp.MustCompile(`^next\s+(` + wdAlt + `)$`)
	todayRe    = regexp.MustCompile(`^(today|eod|end of day)$`)
	tomorrowRe = regexp.MustCompile(`^(tomorrow|eod tomorrow)$`)
	eowRe      = regexp.MustCompile(`^end of (?:this )?week$`)
	eonwRe     = regexp.MustCompile(`^end of next week$`)
	eomRe      = regexp.MustCompile(`^end of (?:the )?month$`)
	eonmRe     = regexp.MustCompile(`^end of (` + monAlt + `)$`)
	midRe      = regexp.MustCompile(`^mid[- ]?(` + monAlt + `)$`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

// parseExpr recognises a complete date expression. The whole text must match
// after trimming whitespace and trailing punctuation (CL-13).
func parseExpr(s string) (expr, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimRight(s, ".,;")
	s = strings.TrimSpace(spaceRe.ReplaceAllString(s, " "))
	if s == "" {
		return expr{}, false
	}
	if m := isoRe.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return expr{kind: kISO, year: y, month: time.Month(mo), day: d, weekday: -1}, true
	}
	if m := dmRe.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[4])
		return expr{kind: kDayMonth, year: y, month: monthNames[m[3]], day: d, weekday: wdOf(m[1])}, true
	}
	if m := mdRe.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[3])
		y, _ := strconv.Atoi(m[4])
		return expr{kind: kDayMonth, year: y, month: monthNames[m[2]], day: d, weekday: wdOf(m[1])}, true
	}
	if m := wdRe.FindStringSubmatch(s); m != nil {
		return expr{kind: kWeekday, weekday: wdOf(m[1])}, true
	}
	if m := nextWdRe.FindStringSubmatch(s); m != nil {
		return expr{kind: kNextWeekday, weekday: wdOf(m[1])}, true
	}
	switch {
	case todayRe.MatchString(s):
		return expr{kind: kToday, weekday: -1}, true
	case tomorrowRe.MatchString(s):
		return expr{kind: kTomorrow, weekday: -1}, true
	case eowRe.MatchString(s):
		return expr{kind: kEndOfWeek, weekday: -1}, true
	case eonwRe.MatchString(s):
		return expr{kind: kEndOfNextWeek, weekday: -1}, true
	case eomRe.MatchString(s):
		return expr{kind: kEndOfMonth, weekday: -1}, true
	}
	if m := eonmRe.FindStringSubmatch(s); m != nil {
		return expr{kind: kEndOfNamedMonth, month: monthNames[m[1]], weekday: -1}, true
	}
	if m := midRe.FindStringSubmatch(s); m != nil {
		return expr{kind: kMidMonth, month: monthNames[m[1]], weekday: -1}, true
	}
	return expr{}, false
}

func wdOf(s string) int {
	if s == "" {
		return -1
	}
	return int(weekdayNames[s])
}

// mondayIndex maps a weekday to 0 (Monday) .. 6 (Sunday).
func mondayIndex(w time.Weekday) int { return (int(w) + 6) % 7 }

func mondayOf(d model.Date) model.Date { return d.AddDays(-mondayIndex(d.Weekday())) }

// lastDayOf returns the last day of month m in year y.
func lastDayOf(y int, m time.Month) model.Date {
	t := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	return model.FromTime(t)
}

// yearFor picks the year for a year-less month/day date: D's year, or the
// following year when the date would be more than 60 days before D (DR-03).
func yearFor(d model.Date, m time.Month, day int, last bool) (model.Date, bool) {
	y := d.Time().Year()
	mk := func(y int) (model.Date, bool) {
		if last {
			return lastDayOf(y, m), true
		}
		return model.MakeDate(y, m, day)
	}
	c, ok := mk(y)
	if !ok {
		return "", false
	}
	if c.Before(d.AddDays(-60)) {
		return mk(y + 1)
	}
	return c, true
}

// resolve turns an expression into a date relative to the meeting date d
// (rules DR-01..DR-17). It never reads Today.
func (e expr) resolve(d model.Date, st dstate) (model.Date, model.Flags, string) {
	if e.kind == kISO {
		if dt, ok := model.MakeDate(e.year, e.month, e.day); ok {
			return dt, nil, "DR-01"
		}
		return "", model.NewFlags(model.FlagDateInvalid), "DR-02"
	}
	if st == dUnknown || d.Empty() {
		return "", model.NewFlags(model.FlagDateUnresolved), "DR-16"
	}
	var out model.Date
	var flags model.Flags
	rule := ""
	switch e.kind {
	case kDayMonth:
		var ok bool
		if e.year != 0 {
			out, ok = model.MakeDate(e.year, e.month, e.day)
			rule = "DR-04"
		} else {
			out, ok = yearFor(d, e.month, e.day, false)
			rule = "DR-03"
		}
		if !ok {
			return "", model.NewFlags(model.FlagDateInvalid), "DR-02"
		}
		if e.weekday >= 0 {
			rule = "DR-05"
			if int(out.Weekday()) != e.weekday {
				flags = flags.Add(model.FlagDateConflict)
			}
		}
	case kWeekday: // DR-06: strictly after D
		n := (e.weekday - int(d.Weekday()) + 7) % 7
		if n == 0 {
			n = 7
		}
		out = d.AddDays(n)
		rule = "DR-06"
	case kNextWeekday: // DR-07: that weekday in the following calendar week
		out = mondayOf(d).AddDays(7 + mondayIndex(time.Weekday(e.weekday)))
		flags = flags.Add(model.FlagDateAmbiguous)
		rule = "DR-07"
	case kToday: // DR-08
		out, rule = d, "DR-08"
	case kTomorrow: // DR-09
		out, rule = d.AddDays(1), "DR-09"
	case kEndOfWeek: // DR-10
		fri := mondayOf(d).AddDays(4)
		out = fri
		if fri.Before(d) {
			out = d
		}
		flags = flags.Add(model.FlagDateAmbiguous)
		rule = "DR-10"
	case kEndOfNextWeek: // DR-11
		out = mondayOf(d).AddDays(7 + 4)
		flags = flags.Add(model.FlagDateAmbiguous)
		rule = "DR-11"
	case kEndOfMonth: // DR-12
		out = lastDayOf(d.Time().Year(), d.Time().Month())
		rule = "DR-12"
	case kEndOfNamedMonth: // DR-13
		out, _ = yearFor(d, e.month, 0, true)
		rule = "DR-13"
	case kMidMonth: // DR-14
		out, _ = yearFor(d, e.month, 15, false)
		flags = flags.Add(model.FlagDateApproximate)
		rule = "DR-14"
	}
	if st == dInferred { // DR-17
		flags = flags.Add(model.FlagDateInferred)
		rule += "+DR-17"
	}
	return out, flags, rule
}
