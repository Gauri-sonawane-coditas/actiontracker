package list

import "actiontrack/internal/core/model"

// JSON shapes of SP-LST-12; members appear in struct order.
type jsonCompletion struct {
	Source string     `json:"source"`
	Date   model.Date `json:"date"`
}

type jsonOverrides struct {
	Done  *model.DoneOverride  `json:"done"`
	Owner *model.OwnerOverride `json:"owner"`
}

type jsonOcc struct {
	File             string        `json:"file"`
	Line             int           `json:"line"`
	Raw              string        `json:"raw"`
	Kind             string        `json:"kind"`
	Checked          bool          `json:"checked"`
	OwnerText        string        `json:"owner_text"`
	CollaboratorText string        `json:"collaborator_text"`
	Description      string        `json:"description"`
	Due              model.Due     `json:"due"`
	Meeting          model.Meeting `json:"meeting"`
}

type jsonItem struct {
	ID            int             `json:"id"`
	Key           string          `json:"key"`
	Status        model.Status    `json:"status"`
	State         string          `json:"state"`
	Owner         model.Owner     `json:"owner"`
	Collaborators []string        `json:"collaborators"`
	Description   string          `json:"description"`
	Due           model.Due       `json:"due"`
	Flags         model.Flags     `json:"flags"`
	Orphaned      bool            `json:"orphaned"`
	Completion    *jsonCompletion `json:"completion"`
	Overrides     jsonOverrides   `json:"overrides"`
	Occurrences   []jsonOcc       `json:"occurrences"`
	Created       string          `json:"created"`
	Updated       string          `json:"updated"`
}

func toJSON(it *model.Item, today model.Date) jsonItem {
	j := jsonItem{
		ID: it.ID, Key: it.Key, Status: it.Status(today), State: it.State, Owner: it.Owner,
		Collaborators: it.Collaborators, Description: it.Description, Due: it.Due, Flags: it.Flags,
		Orphaned: it.Orphaned, Overrides: jsonOverrides{Done: it.Overrides.Done, Owner: it.Overrides.Owner},
		Occurrences: make([]jsonOcc, 0, len(it.Occurrences)), Created: it.Created, Updated: it.Updated,
	}
	if it.Completion != nil {
		j.Completion = &jsonCompletion{Source: it.Completion.Source, Date: it.Completion.Date}
	}
	for _, o := range it.Occurrences {
		j.Occurrences = append(j.Occurrences, jsonOcc{
			File: o.File, Line: o.Line, Raw: o.Raw, Kind: o.Kind, Checked: o.Checked, OwnerText: o.OwnerText,
			CollaboratorText: o.CollaboratorText, Description: o.Description, Due: o.Due, Meeting: o.Meeting,
		})
	}
	return j
}
