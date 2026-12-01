package followup

import (
	"sort"

	"actiontrack/internal/core/model"
)

// selection holds the items chosen for one person (SP-FUP-03..05).
type selection struct {
	overdue   []*model.Item
	open      []*model.Item
	ambiguous []*model.Item // candidates, only listed with --include-ambiguous
}

func (s selection) empty(includeAmbiguous bool) bool {
	return len(s.overdue) == 0 && len(s.open) == 0 && (!includeAmbiguous || len(s.ambiguous) == 0)
}

// dueBefore orders by due date ascending, items without a due date last,
// then by ID (SP-FUP-04).
func sortByDue(items []*model.Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if (a.Due.Date == "") != (b.Due.Date == "") {
			return a.Due.Date != ""
		}
		if a.Due.Date != b.Due.Date {
			return a.Due.Date < b.Due.Date
		}
		return a.ID < b.ID
	})
}

// selectItems picks the person's open and overdue items. Done and orphaned
// items, group and unassigned items, and items where the person is only a
// collaborator are excluded. Items whose owner is ambiguous between several
// people including this one are kept apart.
func selectItems(data *model.Data, person string, today model.Date) selection {
	var s selection
	for i := range data.Items {
		it := &data.Items[i]
		if it.Orphaned || it.Status(today) == model.StatusDone {
			continue
		}
		switch it.Owner.Kind {
		case model.OwnerKindPerson:
			if !it.Owner.HasName(person) {
				continue
			}
			if it.Status(today) == model.StatusOverdue {
				s.overdue = append(s.overdue, it)
			} else {
				s.open = append(s.open, it)
			}
		case model.OwnerKindAmbiguous:
			for _, c := range it.Owner.Candidates {
				if c == person {
					s.ambiguous = append(s.ambiguous, it)
					break
				}
			}
		}
	}
	sortByDue(s.overdue)
	sortByDue(s.open)
	sortByDue(s.ambiguous)
	return s
}
