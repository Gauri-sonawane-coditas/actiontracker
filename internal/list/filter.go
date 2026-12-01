package list

import (
	"sort"
	"strings"

	"actiontrack/internal/core/model"
	"actiontrack/internal/core/people"
)

// ownerMatcher builds the --owner predicate (SP-LST-04): group and unassigned
// keywords select those kinds; names are matched with the core primitive
// against the item's effective owner. Ambiguous items match first-name
// queries only, and collaborators are never matched.
func ownerMatcher(query string) func(*model.Item) bool {
	switch people.LookupPerson(query, nil).Kind {
	case people.FoundGroup:
		return func(it *model.Item) bool { return it.Owner.Kind == model.OwnerKindGroup }
	case people.FoundUnassigned:
		return func(it *model.Item) bool { return it.Owner.Kind == model.OwnerKindUnassigned }
	}
	single := len(strings.Fields(strings.TrimRight(strings.TrimPrefix(strings.TrimSpace(query), "@"), ":"))) == 1
	return func(it *model.Item) bool {
		switch it.Owner.Kind {
		case model.OwnerKindPerson:
			return len(people.Match(query, it.Owner.Names)) > 0
		case model.OwnerKindAmbiguous:
			return single && len(people.Match(query, it.Owner.Candidates)) > 0
		case model.OwnerKindUnknown:
			return len(people.Match(query, []string{it.Owner.Text})) > 0
		}
		return false
	}
}

// rank orders overdue items first, then items with a due date, then the
// rest (SP-LST-08).
func rank(it *model.Item, today model.Date) int {
	switch {
	case it.Status(today) == model.StatusOverdue:
		return 0
	case !it.Due.Date.Empty():
		return 1
	default:
		return 2
	}
}

// sortItems orders by rank, due date ascending, then ID.
func sortItems(items []*model.Item, today model.Date) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		ra, rb := rank(a, today), rank(b, today)
		if ra != rb {
			return ra < rb
		}
		if a.Due.Date != b.Due.Date {
			return a.Due.Date < b.Due.Date
		}
		return a.ID < b.ID
	})
}
