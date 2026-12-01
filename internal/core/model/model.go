package model

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Flag marks a value that was inferred or is uncertain (core SP-CORE-05).
// The set is closed: decoding an unknown flag fails.
type Flag string

const (
	FlagMeetingDateInferred     Flag = "meeting_date_inferred"
	FlagMeetingDateUnknown      Flag = "meeting_date_unknown"
	FlagDateInvalid             Flag = "date_invalid"
	FlagDateConflict            Flag = "date_conflict"
	FlagDateAmbiguous           Flag = "date_ambiguous"
	FlagDateApproximate         Flag = "date_approximate"
	FlagDateUnresolved          Flag = "date_unresolved"
	FlagDateInferred            Flag = "date_inferred"
	FlagOwnerAmbiguous          Flag = "owner_ambiguous"
	FlagOwnerInferredFromRoster Flag = "owner_inferred_from_roster"
	FlagOwnerUnknown            Flag = "owner_unknown"
)

var validFlags = map[Flag]bool{
	FlagMeetingDateInferred: true, FlagMeetingDateUnknown: true, FlagDateInvalid: true,
	FlagDateConflict: true, FlagDateAmbiguous: true, FlagDateApproximate: true,
	FlagDateUnresolved: true, FlagDateInferred: true, FlagOwnerAmbiguous: true,
	FlagOwnerInferredFromRoster: true, FlagOwnerUnknown: true,
}

// UnmarshalJSON rejects flags outside the closed set.
func (f *Flag) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if !validFlags[Flag(s)] {
		return fmt.Errorf("unknown flag %q", s)
	}
	*f = Flag(s)
	return nil
}

// Flags is a sorted, duplicate-free list of flags. A nil Flags marshals as [].
type Flags []Flag

// NewFlags builds a normalised flag set.
func NewFlags(fs ...Flag) Flags {
	var out Flags
	return out.Add(fs...)
}

// Add returns the set with the given flags added, sorted and de-duplicated.
func (f Flags) Add(more ...Flag) Flags {
	seen := map[Flag]bool{}
	var out Flags
	for _, x := range append(append(Flags{}, f...), more...) {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Has reports whether the flag is present.
func (f Flags) Has(x Flag) bool {
	for _, y := range f {
		if y == x {
			return true
		}
	}
	return false
}

// HasAny reports whether any of the flags is present.
func (f Flags) HasAny(xs ...Flag) bool {
	for _, x := range xs {
		if f.Has(x) {
			return true
		}
	}
	return false
}

// Without returns the set with the given flags removed.
func (f Flags) Without(xs ...Flag) Flags {
	var out Flags
	for _, y := range f {
		drop := false
		for _, x := range xs {
			if x == y {
				drop = true
			}
		}
		if !drop {
			out = append(out, y)
		}
	}
	return out
}

// MarshalJSON writes [] for an empty set.
func (f Flags) MarshalJSON() ([]byte, error) {
	if f == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]Flag(f))
}

// OwnerKind classifies who an item belongs to (core SP-CORE-03).
type OwnerKind string

const (
	OwnerKindPerson     OwnerKind = "person"
	OwnerKindAmbiguous  OwnerKind = "ambiguous"
	OwnerKindGroup      OwnerKind = "group"
	OwnerKindUnassigned OwnerKind = "unassigned"
	OwnerKindUnknown    OwnerKind = "unknown"
)

// Owner is the (effective) owner of an item.
type Owner struct {
	Kind       OwnerKind `json:"kind"`
	Text       string    `json:"text"`       // as written
	Names      []string  `json:"names"`      // person: sorted resolved full names
	Candidates []string  `json:"candidates"` // ambiguous: sorted candidate names
}

// Display returns the owner text shown by list and followup.
func (o Owner) Display() string {
	switch o.Kind {
	case OwnerKindPerson:
		return strings.Join(o.Names, " & ")
	case OwnerKindAmbiguous:
		return strings.Join(o.Candidates, " / ")
	case OwnerKindGroup, OwnerKindUnknown:
		return o.Text
	default:
		return "(unassigned)"
	}
}

// Identity returns the owner part of the duplicate key (ingest SP-ING-28).
func (o Owner) Identity() string {
	switch o.Kind {
	case OwnerKindPerson:
		return lowerJoin(o.Names)
	case OwnerKindAmbiguous:
		return "ambiguous:" + lowerJoin(o.Candidates)
	case OwnerKindGroup:
		return "group"
	case OwnerKindUnknown:
		return "unknown:" + strings.ToLower(strings.TrimSpace(o.Text))
	default:
		return "unassigned"
	}
}

func lowerJoin(ns []string) string {
	l := make([]string, len(ns))
	for i, n := range ns {
		l[i] = strings.ToLower(n)
	}
	sort.Strings(l)
	return strings.Join(l, "+")
}

// HasName reports whether a person-kind owner includes name (exact match).
func (o Owner) HasName(name string) bool {
	for _, n := range o.Names {
		if n == name {
			return true
		}
	}
	return false
}

// Due is a resolved due date with its raw text and flags (SP-CORE-04).
type Due struct {
	Date    Date   `json:"date"`
	RawText string `json:"raw_text"`
	Flags   Flags  `json:"flags"`
}

// Meeting is the snapshot of note metadata kept with each occurrence.
type Meeting struct {
	Title string `json:"title"`
	Date  Date   `json:"date"`
	Flags Flags  `json:"flags"`
}

// Occurrence kinds.
const (
	KindTask   = "task"
	KindAction = "action_line"
	KindTable  = "table_row"
)

// Occurrence is one appearance of an action item in one note (SP-CORE-02).
type Occurrence struct {
	File             string  `json:"file"`
	Line             int     `json:"line"`
	Raw              string  `json:"raw"`
	Kind             string  `json:"kind"`
	Checked          bool    `json:"checked"`
	OwnerText        string  `json:"owner_text"`
	CollaboratorText string  `json:"collaborator_text"`
	Description      string  `json:"description"`
	DueText          string  `json:"due_text"`
	Due              Due     `json:"due"`
	Meeting          Meeting `json:"meeting"`
}

// NoteRecord is the stored record of one ingested file (SP-CORE-02a).
type NoteRecord struct {
	Path         string   `json:"path"`
	Hash         string   `json:"hash"`
	Title        string   `json:"title"`
	Date         Date     `json:"date"`
	DateFlags    Flags    `json:"date_flags"`
	Attendees    []string `json:"attendees"`
	Warnings     []string `json:"warnings"`
	LastIngested string   `json:"last_ingested"`
}

// Completion records how an item became done.
type Completion struct {
	Source string `json:"source"` // "note" or "cli"
	Date   Date   `json:"date"`
	File   string `json:"file"` // for source=note
	Line   int    `json:"line"`
}

// DoneOverride is a manual "done" (done module).
type DoneOverride struct {
	Date Date `json:"date"`
}

// OwnerOverride is a manual owner assignment (done module).
type OwnerOverride struct {
	Name string `json:"name"`
	Date Date   `json:"date"`
}

// Overrides are manual changes that survive re-ingest.
type Overrides struct {
	Done  *DoneOverride  `json:"done"`
	Owner *OwnerOverride `json:"owner"`
}

// Item states.
const (
	StateOpen = "open"
	StateDone = "done"
)

// Item is a tracked action item (SP-CORE-01).
type Item struct {
	ID            int          `json:"id"`
	Key           string       `json:"key"`
	Owner         Owner        `json:"owner"`
	Collaborators []string     `json:"collaborators"`
	Description   string       `json:"description"`
	Due           Due          `json:"due"`
	State         string       `json:"state"`
	Completion    *Completion  `json:"completion"`
	Overrides     Overrides    `json:"overrides"`
	Orphaned      bool         `json:"orphaned"`
	Flags         Flags        `json:"flags"`
	Occurrences   []Occurrence `json:"occurrences"`
	Created       string       `json:"created"`
	Updated       string       `json:"updated"`
}

// Status is the displayed status of an item.
type Status string

const (
	StatusOpen    Status = "open"
	StatusDone    Status = "done"
	StatusOverdue Status = "overdue"
)

// Status derives the displayed status at today (SP-CORE-06). It is never
// stored. An item due exactly today is open; an item with no due date is
// never overdue.
func (it *Item) Status(today Date) Status {
	if it.State == StateDone {
		return StatusDone
	}
	if !it.Due.Date.Empty() && it.Due.Date.Before(today) {
		return StatusOverdue
	}
	return StatusOpen
}

// Governing returns the item's latest occurrence (last in stored order), or
// nil when the item has none.
func (it *Item) Governing() *Occurrence {
	if len(it.Occurrences) == 0 {
		return nil
	}
	return &it.Occurrences[len(it.Occurrences)-1]
}

// SchemaVersion is the store schema version this build reads and writes.
const SchemaVersion = 1

// Data is the whole persisted store document (SP-CORE-13).
type Data struct {
	SchemaVersion int          `json:"schema_version"`
	NextID        int          `json:"next_id"`
	Notes         []NoteRecord `json:"notes"`
	Items         []Item       `json:"items"`
}

// NewData returns an empty store document.
func NewData() *Data {
	return &Data{SchemaVersion: SchemaVersion, NextID: 1, Notes: []NoteRecord{}, Items: []Item{}}
}

// Item returns the item with the given ID, or nil.
func (d *Data) Item(id int) *Item {
	i := sort.Search(len(d.Items), func(i int) bool { return d.Items[i].ID >= id })
	if i < len(d.Items) && d.Items[i].ID == id {
		return &d.Items[i]
	}
	return nil
}

// Normalize sorts notes by path and items by ID, and replaces nil slices
// with empty ones so the encoding is stable (SP-CORE-13).
func (d *Data) Normalize() {
	sort.Slice(d.Notes, func(i, j int) bool { return d.Notes[i].Path < d.Notes[j].Path })
	sort.Slice(d.Items, func(i, j int) bool { return d.Items[i].ID < d.Items[j].ID })
	if d.Notes == nil {
		d.Notes = []NoteRecord{}
	}
	if d.Items == nil {
		d.Items = []Item{}
	}
	for i := range d.Notes {
		n := &d.Notes[i]
		if n.Attendees == nil {
			n.Attendees = []string{}
		}
		if n.Warnings == nil {
			n.Warnings = []string{}
		}
	}
	for i := range d.Items {
		it := &d.Items[i]
		if it.Collaborators == nil {
			it.Collaborators = []string{}
		}
		if it.Occurrences == nil {
			it.Occurrences = []Occurrence{}
		}
		if it.Owner.Names == nil {
			it.Owner.Names = []string{}
		}
		if it.Owner.Candidates == nil {
			it.Owner.Candidates = []string{}
		}
	}
}
