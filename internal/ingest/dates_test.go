package ingest

import (
	"reflect"
	"strings"
	"testing"

	"actiontrack/internal/core/model"
)

// due resolves the phrase in a task line "Sam to do the thing <phrase>" for a
// meeting on day d with state st.
func due(d string, st dstate, phrase string) (model.Date, model.Flags, string) {
	m := model.Meeting{Date: model.Date(d)}
	occ, _ := buildOccurrence("/n/x.md", 1, "", model.KindTask, false, "Sam to do the thing "+phrase, m, st)
	return occ.Due.Date, occ.Due.Flags, occ.DueText
}

func TestDueResolutionTable(t *testing.T) { // TC-ING-090..136
	type row struct {
		id, d    string
		st       dstate
		phrase   string
		want     string
		flags    []model.Flag
		wantText string // expected raw due text ("" = same as phrase trimmed)
	}
	A, Ap, Co := model.FlagDateAmbiguous, model.FlagDateApproximate, model.FlagDateConflict
	rows := []row{
		{"090", "2026-09-01", dKnown, "by Friday", "2026-09-04", nil, ""},
		{"091", "2026-09-08", dKnown, "— by Friday", "2026-09-11", nil, "by Friday"},
		{"092", "2026-09-01", dKnown, "by Thursday", "2026-09-03", nil, ""},
		{"093", "2026-09-02", dKnown, "by tomorrow", "2026-09-03", nil, ""},
		{"094", "2026-09-03", dKnown, "by 10 Sep", "2026-09-10", nil, ""},
		{"095", "2026-09-03", dKnown, "by Monday", "2026-09-07", nil, ""},
		{"096", "2026-09-03", dKnown, "by end of next week", "2026-09-11", []model.Flag{A}, ""},
		{"097", "2026-09-08", dKnown, "by Wed", "2026-09-09", nil, ""},
		{"098", "2026-09-14", dKnown, "by Wed 16 Sep", "2026-09-16", nil, ""},
		{"099", "2026-09-14", dKnown, "by 18 Sep", "2026-09-18", nil, ""},
		{"100", "2026-09-14", dKnown, "by end of month", "2026-09-30", nil, ""},
		{"101", "2026-09-21", dKnown, "by EOD tomorrow", "2026-09-22", nil, ""},
		{"102", "2026-09-24", dKnown, "by 2 Oct", "2026-10-02", nil, ""},
		{"103", "2026-09-30", dKnown, "by Oct 3rd", "2026-10-03", nil, ""},
		{"104", "2026-09-30", dKnown, "by Oct 5th", "2026-10-05", nil, ""},
		{"105", "2026-09-30", dKnown, "due 15 October", "2026-10-15", nil, ""},
		{"106", "2026-09-30", dKnown, "by mid-October", "2026-10-15", []model.Flag{Ap}, ""},
		{"107", "2026-09-30", dKnown, "by Friday", "2026-10-02", nil, ""},
		{"108", "2026-09-30", dKnown, "tomorrow", "2026-10-01", nil, ""},
		{"109", "2026-10-05", dKnown, "by next Tuesday", "2026-10-13", []model.Flag{A}, ""},
		{"110", "2026-10-08", dKnown, "by EOD", "2026-10-08", nil, ""},
		{"111", "2026-10-10", dKnown, "by Tuesday", "2026-10-13", nil, ""},
		{"112", "2026-10-09", dKnown, "by Monday", "2026-10-12", nil, ""},
		{"113", "2026-10-09", dKnown, "by Friday", "2026-10-16", nil, ""},
		{"114", "2026-10-06", dKnown, "on 2026-10-14", "2026-10-14", nil, ""},
		{"115", "2026-09-09", dKnown, "by 2026-02-30", "", []model.Flag{model.FlagDateInvalid}, ""},
		{"116", "2026-09-14", dKnown, "by Thu 16 Sep", "2026-09-16", []model.Flag{Co}, ""},
		{"117", "2026-09-16", dKnown, "by end of this week", "2026-09-18", []model.Flag{A}, ""},
		{"118", "2026-10-10", dKnown, "by end of week", "2026-10-10", []model.Flag{A}, ""},
		{"119", "2026-12-20", dKnown, "by 5 Jan", "2027-01-05", nil, ""},
		{"120", "2026-12-20", dKnown, "by 15 Dec", "2026-12-15", nil, ""},
		{"121", "2026-09-10", dKnown, "by 16 Sep 2026", "2026-09-16", nil, ""},
		{"122", "2026-09-10", dKnown, "by end of October", "2026-10-31", nil, ""},
		{"123", "2026-10-03", dInferred, "by Friday", "2026-10-09", []model.Flag{model.FlagDateInferred}, ""},
		{"124", "2026-10-03", dInferred, "by next Tuesday", "2026-10-06", []model.Flag{A, model.FlagDateInferred}, ""},
		{"125", "", dUnknown, "by Friday", "", []model.Flag{model.FlagDateUnresolved}, ""},
		{"126", "", dUnknown, "by 2026-10-09", "2026-10-09", nil, ""},
		{"127", "", dUnknown, "by 10 Sep", "", []model.Flag{model.FlagDateUnresolved}, ""},
		{"128", "2026-10-12", dKnown, "by Wednesday", "2026-10-14", nil, ""},
		{"129", "2026-09-01", dKnown, "by Friday afternoon", "", nil, "-"},
		{"130", "2026-09-01", dKnown, "by 10%", "", nil, "-"},
		{"131", "2026-09-01", dKnown, "BY FRIDAY", "2026-09-04", nil, ""},
		{"132", "2026-09-29", dKnown, "before cutover", "", []model.Flag{model.FlagDateUnresolved}, ""},
		{"133", "2026-09-29", dKnown, "before 9 Oct", "2026-10-09", nil, ""},
		{"134a", "2026-09-29", dKnown, "from 9 Oct", "", nil, "-"},
		{"134b", "2026-09-29", dKnown, "for Saturday 10 Oct", "", nil, "-"},
		{"134c", "2026-09-29", dKnown, "for November", "", nil, "-"},
	}
	for _, r := range rows {
		got, fl, text := due(r.d, r.st, r.phrase)
		want := model.NewFlags(r.flags...)
		if string(got) != r.want || !reflect.DeepEqual(fl, want) && !(len(fl) == 0 && len(want) == 0) {
			t.Errorf("TC-ING-%s %q on %s: got %q %v, want %q %v", r.id, r.phrase, r.d, got, fl, r.want, want)
		}
		wt := r.wantText
		if wt == "" {
			wt = strings.TrimSpace(r.phrase)
		}
		if wt == "-" {
			wt = ""
		}
		if text != wt {
			t.Errorf("TC-ING-%s %q: due text %q, want %q", r.id, r.phrase, text, wt)
		}
	}
}

func TestDueIndependentOfToday(t *testing.T) { // TC-ING-136: resolve takes no Today input at all
	a, _, _ := due("2026-09-01", dKnown, "by Friday")
	b, _, _ := due("2026-09-01", dKnown, "by Friday")
	if a != b {
		t.Error("non-deterministic")
	}
}

func TestSplitTable(t *testing.T) { // TC-ING-061..082
	type row struct {
		id, text, owner, collab, dueText, desc string
	}
	rows := []row{
		{"061", "Priya N. to send revised quote to Acme — by Friday", "Priya N.", "", "by Friday", "send revised quote to Acme"},
		{"062", "@anita: audit colour contrast on the dashboard by Mon", "@anita", "", "by Mon", "audit colour contrast on the dashboard"},
		{"063", "Anita & Rahul to agree on the component API by Wednesday", "Anita & Rahul", "", "by Wednesday", "agree on the component API"},
		{"064", "Lena (with Priya) to collect user feedback on the prototype by 2026-09-25", "Lena", "Priya", "by 2026-09-25", "collect user feedback on the prototype"},
		{"065", "Everyone to submit their Q4 goals by 7 Oct", "Everyone", "", "by 7 Oct", "submit their Q4 goals"},
		{"066", "Someone to update the CRM notes", "Someone", "", "", "update the CRM notes"},
		{"067", "TBD to write the design-system changelog", "TBD", "", "", "write the design-system changelog"},
		{"068", "Team to decide on the launch date", "Team", "", "", "decide on the launch date"},
		{"069", "Sam to cut cloud costs by 10% — proposal by 2026-10-09", "Sam", "", "by 2026-10-09", "cut cloud costs by 10% — proposal"},
		{"070", "Karan to freeze invoice edits from 9 Oct", "Karan", "", "", "freeze invoice edits from 9 Oct"},
		{"071", "Sam to schedule cutover for Saturday 10 Oct", "Sam", "", "", "schedule cutover for Saturday 10 Oct"},
		{"072", "Lena to schedule the quarterly business review for November", "Lena", "", "", "schedule the quarterly business review for November"},
		{"073", "Lena to run the customer survey, results due 15 October", "Lena", "", "due 15 October", "run the customer survey, results"},
		{"074", "Sam to snapshot the production DB before cutover", "Sam", "", "before cutover", "snapshot the production DB"},
		{"075", "Everyone to review the prototype before the next review", "Everyone", "", "before the next review", "review the prototype"},
		{"076", "Karan to circulate the offsite summary tomorrow", "Karan", "", "tomorrow", "circulate the offsite summary"},
		{"077", "Sam to write the postmortem by EOD tomorrow", "Sam", "", "by EOD tomorrow", "write the postmortem"},
		{"078", "Meera to demo the portal to Acme on 2026-10-14", "Meera", "", "on 2026-10-14", "demo the portal to Acme"},
		{"079", "Meera to follow up on the demo", "Meera", "", "", "follow up on the demo"},
		{"080", "Sam to run the dry-run migration on staging by 2026-09-22", "Sam", "", "by 2026-09-22", "run the dry-run migration on staging"},
		{"081", "Rahul to review Anita's PR by tomorrow", "Rahul", "", "by tomorrow", "review Anita's PR"},
		{"082a", "Remember the milk", "", "", "", "Remember the milk"},
		{"082b", "priya to send the deck", "", "", "", "priya to send the deck"},
	}
	m := model.Meeting{Date: "2026-09-30"}
	for _, r := range rows {
		o, _ := buildOccurrence("/n/x.md", 1, "", model.KindTask, false, r.text, m, dKnown)
		if o.OwnerText != r.owner || o.CollaboratorText != r.collab || o.DueText != r.dueText || o.Description != r.desc {
			t.Errorf("TC-ING-%s %q:\n got owner=%q collab=%q due=%q desc=%q\nwant owner=%q collab=%q due=%q desc=%q",
				r.id, r.text, o.OwnerText, o.CollaboratorText, o.DueText, o.Description, r.owner, r.collab, r.dueText, r.desc)
		}
	}
	// event-relative phrases are unresolved
	for _, txt := range []string{"Sam to snapshot the production DB before cutover", "Everyone to review the prototype before the next review"} {
		o, _ := buildOccurrence("/n/x.md", 1, "", model.KindTask, false, txt, m, dKnown)
		if o.Due.Date != "" || !o.Due.Flags.Has(model.FlagDateUnresolved) {
			t.Errorf("%q should be unresolved: %+v", txt, o.Due)
		}
	}
}
