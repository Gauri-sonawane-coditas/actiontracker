// Package people holds the roster and the name-matching primitives shared by
// ingest, list, done and followup (core SP-CORE-08..11).
package people

import (
	"sort"
	"strings"
	"unicode"

	"actiontrack/internal/core/model"
)

// Group and unassigned keywords (SP-CORE-10), lower case.
var (
	groupKeywords      = map[string]bool{"everyone": true, "team": true, "all": true}
	unassignedKeywords = map[string]bool{"someone": true, "tbd": true, "owner": true, "nobody": true}
)

// IsGroupKeyword reports whether s is a group keyword (case-insensitive).
func IsGroupKeyword(s string) bool { return groupKeywords[strings.ToLower(strings.TrimSpace(s))] }

// IsUnassignedKeyword reports whether s is an unassigned keyword.
func IsUnassignedKeyword(s string) bool {
	return unassignedKeywords[strings.ToLower(strings.TrimSpace(s))]
}

// words normalises a name token: surrounding whitespace and punctuation,
// a leading "@" and a trailing ":" are ignored, case is folded, and each word
// loses a trailing period ("N." becomes "n").
func words(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	s = strings.TrimRight(s, ":")
	var out []string
	for _, w := range strings.Fields(s) {
		w = strings.Trim(w, ",;:!?\"()[]")
		w = strings.TrimRight(w, ".")
		if w != "" {
			out = append(out, strings.ToLower(w))
		}
	}
	return out
}

// Key returns the canonical comparison form of a name.
func Key(s string) string { return strings.Join(words(s), " ") }

// Match returns the candidates (full names) that token matches (SP-CORE-09):
//   - a single word matches a candidate's first name;
//   - "First I" / "First I." (second word is one letter) matches when first
//     names are equal and the surname starts with that letter;
//   - anything else matches on full-name equality.
func Match(token string, candidates []string) []string {
	tw := words(token)
	if len(tw) == 0 {
		return nil
	}
	var out []string
	for _, c := range candidates {
		cw := words(c)
		if len(cw) == 0 {
			continue
		}
		ok := false
		switch {
		case len(tw) == 1:
			ok = tw[0] == cw[0]
		case len(tw) == 2 && len([]rune(tw[1])) == 1:
			if tw[0] == cw[0] && len(cw) > 1 {
				r := []rune(tw[1])[0]
				sr := []rune(strings.Join(cw[1:], " "))[0]
				ok = unicode.ToLower(r) == unicode.ToLower(sr)
			}
		default:
			ok = strings.Join(tw, " ") == strings.Join(cw, " ")
		}
		if ok {
			out = append(out, c)
		}
	}
	return out
}

// Roster returns the distinct full names found in the attendee lists of the
// given notes, compared after normalisation (SP-CORE-08). The first-seen
// spelling (notes taken in path order) is kept; the result is sorted by name.
func Roster(notes []model.NoteRecord) []string {
	ns := append([]model.NoteRecord(nil), notes...)
	sort.Slice(ns, func(i, j int) bool { return ns[i].Path < ns[j].Path })
	seen := map[string]bool{}
	var out []string
	for _, n := range ns {
		for _, a := range n.Attendees {
			name := strings.TrimSpace(strings.Trim(strings.TrimSpace(a), ",;"))
			k := Key(name)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// FoundKind is the result category of LookupPerson.
type FoundKind int

const (
	FoundNone FoundKind = iota
	FoundPerson
	FoundAmbiguous
	FoundGroup
	FoundUnassigned
)

// Lookup is the result of LookupPerson.
type Lookup struct {
	Kind       FoundKind
	Name       string   // FoundPerson
	Candidates []string // FoundAmbiguous
}

// LookupPerson resolves user input (list --owner, followup, assign) against
// the roster (SP-CORE-11).
func LookupPerson(text string, roster []string) Lookup {
	k := Key(text)
	if groupKeywords[k] || k == "group" {
		return Lookup{Kind: FoundGroup}
	}
	if unassignedKeywords[k] || k == "unassigned" {
		return Lookup{Kind: FoundUnassigned}
	}
	m := Match(text, roster)
	switch len(m) {
	case 0:
		return Lookup{Kind: FoundNone}
	case 1:
		return Lookup{Kind: FoundPerson, Name: m[0]}
	default:
		sort.Strings(m)
		return Lookup{Kind: FoundAmbiguous, Candidates: m}
	}
}
