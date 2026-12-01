package ingest

import (
	"regexp"
	"strings"

	"actiontrack/internal/core/people"
)

const nameWord = `\p{Lu}[\p{L}'’-]*\.?`

var (
	nameRe   = regexp.MustCompile(`^` + nameWord + `(?:\s+` + nameWord + `){0,2}$`)
	withRe   = regexp.MustCompile(`(?i)^(.*?)\s*\(\s*with\s+(.+?)\s*\)$`)
	toRe     = regexp.MustCompile(`(?i)\sto\s`)
	handleRe = regexp.MustCompile(`(?i)^@([\p{L}\d._-]+)(?::\s*|\s+to\s+)(.*)$`)
	joinRe   = regexp.MustCompile(`(?i)\s*&\s*|\s+and\s+`)
)

// splitNames splits "A & B" / "A and B" into names.
func splitNames(s string) []string {
	var out []string
	for _, p := range joinRe.Split(strings.TrimSpace(s), -1) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func validNameList(s string) bool {
	ns := splitNames(s)
	if len(ns) == 0 {
		return false
	}
	for _, n := range ns {
		if !nameRe.MatchString(n) {
			return false
		}
	}
	return true
}

// splitOwner implements SP-ING-21: it returns the owner text, the
// collaborator text and the remainder after the owner's " to ". ok is false
// when the text has no recognisable owner (the whole text is then the
// remainder and the item is unassigned).
func splitOwner(text string) (owner, collab, rest string, ok bool) {
	text = strings.TrimSpace(text)
	if m := handleRe.FindStringSubmatch(text); m != nil {
		return "@" + m[1], "", strings.TrimSpace(m[2]), true
	}
	loc := toRe.FindStringIndex(text)
	if loc == nil {
		return "", "", text, false
	}
	cand := strings.TrimSpace(text[:loc[0]])
	rest = strings.TrimSpace(text[loc[1]:])
	if people.IsGroupKeyword(cand) || people.IsUnassignedKeyword(cand) {
		return cand, "", rest, true
	}
	if m := withRe.FindStringSubmatch(cand); m != nil && validNameList(m[1]) && validNameList(m[2]) {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), rest, true
	}
	if validNameList(cand) {
		return cand, "", rest, true
	}
	return "", "", text, false
}

var (
	markerRe   = regexp.MustCompile(`(?i)\b(due by|due|by|on|before|deadline)\b:?`)
	bareDueRe  = regexp.MustCompile(`(?i)\b(eod tomorrow|tomorrow|today|eod)\s*[.,;]?$`)
	beforeWord = "before"
)

// duePhrase is the result of due-phrase extraction (SP-ING-22).
type duePhrase struct {
	found    bool
	text     string // marker + expression as written, e.g. "by Friday"
	expr     expr
	hasExpr  bool // false for an event-relative phrase (unresolved)
	cutStart int  // byte index in the remainder where the phrase starts
}

// extractDue finds the due phrase in the remainder: the rightmost marker
// followed by a complete date expression; else an event-relative "before …";
// else a bare trailing today/tomorrow/EOD. "from" and "for" are never markers.
func extractDue(rest string) duePhrase {
	ms := markerRe.FindAllStringSubmatchIndex(rest, -1)
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		after := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest[m[1]:]), ".,;"))
		if after == "" {
			continue
		}
		if e, ok := parseExpr(after); ok {
			return duePhrase{found: true, text: strings.TrimSpace(strings.TrimRight(rest[m[0]:], ".,; ")), expr: e, hasExpr: true, cutStart: m[0]}
		}
	}
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		if strings.ToLower(rest[m[2]:m[3]]) != beforeWord {
			continue
		}
		after := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest[m[1]:]), ".,;"))
		if after != "" {
			return duePhrase{found: true, text: strings.TrimSpace(strings.TrimRight(rest[m[0]:], ".,; ")), cutStart: m[0]}
		}
		break
	}
	if loc := bareDueRe.FindStringIndex(rest); loc != nil {
		txt := strings.TrimSpace(strings.TrimRight(rest[loc[0]:], ".,; "))
		if e, ok := parseExpr(txt); ok {
			return duePhrase{found: true, text: txt, expr: e, hasExpr: true, cutStart: loc[0]}
		}
	}
	return duePhrase{}
}

// cleanDescription removes the due phrase from the remainder and trims
// whitespace and dangling separators (SP-ING-23).
func cleanDescription(rest string, due duePhrase) string {
	desc := rest
	if due.found {
		desc = rest[:due.cutStart]
	}
	const seps = " \t—–-,;:"
	out := strings.Trim(desc, seps)
	if out == "" {
		out = strings.Trim(strings.TrimSpace(rest), seps)
	}
	if out == "" {
		out = strings.TrimSpace(rest)
	}
	return out
}
