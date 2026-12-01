package ingest

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"actiontrack/internal/core/model"
	"actiontrack/internal/core/people"
	"actiontrack/internal/core/store"
)

var (
	articleRe = regexp.MustCompile(`\b(a|an|the)\b`)
	nonWordRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)
)

// normalizeDescription implements the key normalisation of SP-ING-28:
// lower-case, drop articles, punctuation to spaces, collapse whitespace.
func normalizeDescription(s string) string {
	s = strings.ToLower(s)
	s = articleRe.ReplaceAllString(s, " ")
	s = nonWordRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// poolOcc is one occurrence taking part in a rebuild.
type poolOcc struct {
	occ   model.Occurrence
	isNew bool // parsed in this run
	res   ownerRes
	key   string
}

// before orders occurrences: meeting date ascending with unknown dates first,
// then file path, then line (SP-ING-27).
func occBefore(a, b model.Occurrence) bool {
	if a.Meeting.Date != b.Meeting.Date {
		return a.Meeting.Date < b.Meeting.Date
	}
	if a.File != b.File {
		return a.File < b.File
	}
	return a.Line < b.Line
}

// OrphanInfo names an item orphaned by a run.
type OrphanInfo struct {
	ID          int    `json:"id"`
	Description string `json:"description"`
}

// Rebuilt summarises a rebuild for the report.
type Rebuilt struct {
	New, Updated, Unchanged int
	Merged                  int
	Orphaned                []OrphanInfo
	Warnings                []string
	FileWarnings            map[string][]string // owner-resolution warnings per file path
	Flagged                 Flagged
}

// Flagged counts active items needing attention (SP-ING-32, CL-11).
type Flagged struct {
	AmbiguousOwner int `json:"ambiguous_owner"`
	Unassigned     int `json:"unassigned"`
	InferredDate   int `json:"inferred_date"`
	UnresolvedDate int `json:"unresolved_date"`
}

// Rebuild replaces the notes in parsed, then recomputes every item from all
// stored occurrences: owners are re-resolved against the full roster, groups
// are formed by duplicate key, fields derived latest-wins, IDs allocated for
// new items, vanished items orphaned and overrides re-applied
// (SP-ING-06 step 4, SP-ING-25..31). It mutates d.
func Rebuild(d *model.Data, parsed []*ParsedNote, now string, trace func(string)) Rebuilt {
	out := Rebuilt{FileWarnings: map[string][]string{}}
	processed := map[string]bool{}

	// stage note records (idempotency: keep the old record when the hash is equal)
	notes := map[string]*model.NoteRecord{}
	for i := range d.Notes {
		notes[d.Notes[i].Path] = &d.Notes[i]
	}
	for _, pn := range parsed {
		processed[pn.Record.Path] = true
		if old, ok := notes[pn.Record.Path]; ok && old.Hash == pn.Record.Hash {
			pn.Record = *old
			continue
		}
		rec := pn.Record
		rec.LastIngested = now
		notes[rec.Path] = &rec
	}
	recs := make([]model.NoteRecord, 0, len(notes)) // copy first: the map points into the old backing array
	for _, n := range notes {
		recs = append(recs, *n)
	}
	d.Notes = recs
	sort.Slice(d.Notes, func(i, j int) bool { return d.Notes[i].Path < d.Notes[j].Path })
	notes = map[string]*model.NoteRecord{}
	for i := range d.Notes {
		notes[d.Notes[i].Path] = &d.Notes[i]
	}
	res := newResolver(people.Roster(d.Notes))

	// the pool: occurrences of active items from files not processed now, plus new ones
	var pool []*poolOcc
	oldByKey := map[string]*model.Item{}
	for i := range d.Items {
		it := &d.Items[i]
		oldByKey[it.Key] = it
		if it.Orphaned {
			continue
		}
		for _, o := range it.Occurrences {
			if !processed[o.File] {
				pool = append(pool, &poolOcc{occ: o})
			}
		}
	}
	newOccs := 0
	for _, pn := range parsed {
		for _, o := range pn.Occs {
			pool = append(pool, &poolOcc{occ: o, isNew: true})
			newOccs++
		}
	}
	groups := map[string][]*poolOcc{}
	for _, p := range pool {
		att := []string(nil)
		if n := notes[p.occ.File]; n != nil {
			att = n.Attendees
		}
		p.res = res.resolveOwner(p.occ.OwnerText, p.occ.CollaboratorText, att)
		p.key = p.res.owner.Identity() + "|" + normalizeDescription(p.occ.Description)
		groups[p.key] = append(groups[p.key], p)
		if p.isNew {
			for _, w := range p.res.warnings {
				out.FileWarnings[p.occ.File] = append(out.FileWarnings[p.occ.File], fmt.Sprintf("line %d: %s", p.occ.Line, w))
			}
			if trace != nil {
				trace(fmt.Sprintf("%s:%d: owner: %s", filepath.Base(p.occ.File), p.occ.Line, p.res.why))
			}
		}
	}
	// merged = new occurrences minus the distinct items they map to
	touched := map[string]bool{}
	for _, p := range pool {
		if p.isNew {
			touched[p.key] = true
		}
	}
	out.Merged = newOccs - len(touched)

	// order groups deterministically: by earliest occurrence
	type grp struct {
		key  string
		occs []*poolOcc
	}
	var gs []grp
	for k, ps := range groups {
		sort.Slice(ps, func(i, j int) bool { return occBefore(ps[i].occ, ps[j].occ) })
		gs = append(gs, grp{k, ps})
	}
	sort.Slice(gs, func(i, j int) bool { return occBefore(gs[i].occs[0].occ, gs[j].occs[0].occ) })

	var items []model.Item
	matched := map[string]bool{}
	for _, g := range gs {
		old := oldByKey[g.key]
		it := derive(g.key, g.occs)
		matched[g.key] = true
		if old == nil {
			it.ID = store.AllocID(d)
			it.Created, it.Updated = now, now
			out.New++
		} else {
			it.ID, it.Created = old.ID, old.Created
			it.Overrides = old.Overrides
			applyOverrides(&it, &out)
			it.Updated = old.Updated
			if old.Orphaned || !sameContent(old, &it) {
				it.Updated = now
				out.Updated++
			} else {
				out.Unchanged++
			}
			items = append(items, it)
			continue
		}
		items = append(items, it)
	}
	for i := range d.Items {
		old := d.Items[i]
		if matched[old.Key] {
			continue
		}
		if !old.Orphaned {
			old.Orphaned = true
			old.Updated = now
			out.Orphaned = append(out.Orphaned, OrphanInfo{ID: old.ID, Description: old.Description})
		}
		items = append(items, old)
	}
	d.Items = items
	d.Normalize()
	sort.Slice(out.Orphaned, func(i, j int) bool { return out.Orphaned[i].ID < out.Orphaned[j].ID })
	for i := range d.Items {
		it := &d.Items[i]
		if it.Orphaned {
			continue
		}
		if it.Flags.Has(model.FlagOwnerAmbiguous) {
			out.Flagged.AmbiguousOwner++
		}
		if it.Owner.Kind == model.OwnerKindUnassigned {
			out.Flagged.Unassigned++
		}
		if it.Flags.HasAny(model.FlagDateInferred, model.FlagDateAmbiguous, model.FlagDateApproximate, model.FlagDateConflict) {
			out.Flagged.InferredDate++
		}
		if it.Flags.HasAny(model.FlagDateUnresolved, model.FlagDateInvalid) {
			out.Flagged.UnresolvedDate++
		}
	}
	return out
}

// derive builds an item from a group of occurrences already sorted by
// occBefore (SP-ING-27). The last occurrence is the governing one.
func derive(key string, ps []*poolOcc) model.Item {
	occs := make([]model.Occurrence, len(ps))
	for i, p := range ps {
		occs[i] = p.occ
	}
	gov := ps[len(ps)-1]
	it := model.Item{
		Key:           key,
		Owner:         gov.res.owner,
		Collaborators: gov.res.collabs,
		Description:   gov.occ.Description,
		State:         model.StateOpen,
		Occurrences:   occs,
	}
	flags := gov.res.flags
	// due: the latest occurrence with a resolved date
	for i := len(occs) - 1; i >= 0; i-- {
		if occs[i].Due.Date != "" {
			it.Due = occs[i].Due
			break
		}
	}
	if it.Due.Date == "" {
		for i := len(occs) - 1; i >= 0; i-- {
			if occs[i].DueText != "" {
				it.Due = model.Due{RawText: occs[i].Due.RawText, Flags: occs[i].Due.Flags}
				break
			}
		}
	}
	flags = flags.Add(it.Due.Flags...)
	it.Flags = flags
	if gov.occ.Checked {
		it.State = model.StateDone
		it.Completion = &model.Completion{Source: "note", Date: gov.occ.Meeting.Date, File: gov.occ.File, Line: gov.occ.Line}
	}
	return it
}

// applyOverrides applies manual done/assign records last (SP-ING-31).
func applyOverrides(it *model.Item, out *Rebuilt) {
	if it.Overrides.Done != nil {
		if it.State != model.StateDone {
			if g := it.Governing(); g != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf("item #%d was marked done manually but %s still shows it open", it.ID, filepath.Base(g.File)))
			}
		}
		it.State = model.StateDone
		it.Completion = &model.Completion{Source: "cli", Date: it.Overrides.Done.Date}
	}
	if o := it.Overrides.Owner; o != nil {
		it.Owner = model.Owner{Kind: model.OwnerKindPerson, Text: o.Name, Names: []string{o.Name}}
		it.Flags = it.Flags.Without(model.FlagOwnerAmbiguous, model.FlagOwnerUnknown, model.FlagOwnerInferredFromRoster)
	}
}

// sameContent compares two items ignoring the Updated timestamp.
func sameContent(a, b *model.Item) bool {
	x, y := *a, *b
	x.Updated, y.Updated = "", ""
	x.Orphaned, y.Orphaned = false, false
	bx, _ := json.Marshal(normalizeItem(x))
	by, _ := json.Marshal(normalizeItem(y))
	return string(bx) == string(by)
}

func normalizeItem(it model.Item) model.Item {
	d := model.Data{Items: []model.Item{it}}
	d.Normalize()
	return d.Items[0]
}
