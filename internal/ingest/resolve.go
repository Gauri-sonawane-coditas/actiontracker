package ingest

import (
	"fmt"
	"sort"
	"strings"

	"actiontrack/internal/core/model"
	"actiontrack/internal/core/people"
)

// ownerRes is the outcome of resolving one occurrence's owner (SP-ING-25).
type ownerRes struct {
	owner    model.Owner
	flags    model.Flags
	collabs  []string
	warnings []string
	why      string // trace text
}

// nameResult is the resolution of a single name token.
type nameResult struct {
	persons    []string // exactly one when resolved
	candidates []string // more than one when ambiguous
	fromRoster bool
	step       string
}

// resolver resolves owner text against a note's attendees, then the roster.
type resolver struct {
	roster []string
	canon  map[string]string // normalised key -> roster spelling
}

func newResolver(roster []string) *resolver {
	c := map[string]string{}
	for _, r := range roster {
		c[people.Key(r)] = r
	}
	return &resolver{roster: roster, canon: c}
}

// canonical maps matched names to the roster's spelling and removes repeats.
func (r *resolver) canonical(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		c := r.canon[people.Key(n)]
		if c == "" {
			c = n
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func (r *resolver) resolveName(name string, attendees []string) nameResult {
	if m := r.canonical(people.Match(name, attendees)); len(m) == 1 {
		return nameResult{persons: m, step: "attendees"}
	} else if len(m) > 1 {
		return nameResult{candidates: m, step: "attendees"}
	}
	m := r.canonical(people.Match(name, r.roster))
	switch len(m) {
	case 0:
		return nameResult{step: "roster (no match)"}
	case 1:
		return nameResult{persons: m, fromRoster: true, step: "roster"}
	default:
		return nameResult{candidates: m, step: "roster"}
	}
}

// resolveOwner turns owner and collaborator text into an Owner.
func (r *resolver) resolveOwner(ownerText, collabText string, attendees []string) ownerRes {
	res := ownerRes{}
	text := strings.TrimSpace(ownerText)
	switch {
	case text == "":
		res.owner = model.Owner{Kind: model.OwnerKindUnassigned}
		res.why = "no owner text -> unassigned"
		return res
	case people.IsGroupKeyword(text):
		res.owner = model.Owner{Kind: model.OwnerKindGroup, Text: text}
		res.why = fmt.Sprintf("'%s' -> group", text)
		return res
	case people.IsUnassignedKeyword(text):
		res.owner = model.Owner{Kind: model.OwnerKindUnassigned, Text: text}
		res.why = fmt.Sprintf("'%s' -> unassigned", text)
		return res
	}
	names := splitNames(text)
	var persons, cands []string
	unknown, ambiguous, fromRoster := false, false, false
	var steps []string
	for _, n := range names {
		nr := r.resolveName(n, attendees)
		steps = append(steps, nr.step)
		switch {
		case len(nr.persons) == 1:
			persons = append(persons, nr.persons...)
			fromRoster = fromRoster || nr.fromRoster
		case len(nr.candidates) > 1:
			ambiguous = true
			cands = append(cands, nr.candidates...)
		default:
			unknown = true
		}
	}
	switch {
	case len(names) == 1 && !ambiguous && !unknown:
		res.owner = model.Owner{Kind: model.OwnerKindPerson, Text: text, Names: persons}
		if fromRoster {
			res.flags = res.flags.Add(model.FlagOwnerInferredFromRoster)
		}
		res.why = fmt.Sprintf("'%s' -> %s (%s)", text, persons[0], steps[0])
	case len(names) == 1 && ambiguous:
		c := r.canonical(cands)
		res.owner = model.Owner{Kind: model.OwnerKindAmbiguous, Text: text, Candidates: c}
		res.flags = res.flags.Add(model.FlagOwnerAmbiguous)
		res.why = fmt.Sprintf("'%s' -> ambiguous {%s} (%s)", text, strings.Join(c, ", "), steps[0])
	case len(names) == 1:
		res.owner = model.Owner{Kind: model.OwnerKindUnknown, Text: text}
		res.flags = res.flags.Add(model.FlagOwnerUnknown)
		res.why = fmt.Sprintf("'%s' -> unknown (%s)", text, steps[0])
	case !ambiguous && !unknown:
		p := r.canonical(persons)
		res.owner = model.Owner{Kind: model.OwnerKindPerson, Text: text, Names: p}
		if fromRoster {
			res.flags = res.flags.Add(model.FlagOwnerInferredFromRoster)
		}
		res.why = fmt.Sprintf("'%s' -> %s", text, strings.Join(p, " & "))
	default:
		// Interim rule (CL-17): a co-owner list with an unresolved member.
		c := r.canonical(append(persons, cands...))
		res.owner = model.Owner{Kind: model.OwnerKindAmbiguous, Text: text, Candidates: c}
		res.flags = res.flags.Add(model.FlagOwnerAmbiguous)
		res.warnings = append(res.warnings, "co-owner list is partly unresolved")
		res.why = fmt.Sprintf("'%s' -> ambiguous {%s} (partly unresolved co-owner list)", text, strings.Join(c, ", "))
	}
	for _, cn := range splitNames(collabText) {
		nr := r.resolveName(cn, attendees)
		if len(nr.persons) == 1 {
			res.collabs = append(res.collabs, nr.persons[0])
		} else {
			res.warnings = append(res.warnings, fmt.Sprintf("collaborator '%s' not resolved", cn))
		}
	}
	sort.Strings(res.collabs)
	return res
}
