package model

import (
	"encoding/json"
	"testing"
)

func TestOwnerDisplay(t *testing.T) { // TC-CORE-01
	cases := []struct {
		o    Owner
		want string
	}{
		{Owner{Kind: OwnerKindPerson, Names: []string{"Anita Desai", "Rahul Mehta"}}, "Anita Desai & Rahul Mehta"},
		{Owner{Kind: OwnerKindAmbiguous, Candidates: []string{"Priya Nair", "Priya Shah"}}, "Priya Nair / Priya Shah"},
		{Owner{Kind: OwnerKindGroup, Text: "Everyone"}, "Everyone"},
		{Owner{Kind: OwnerKindUnassigned, Text: "TBD"}, "(unassigned)"},
		{Owner{Kind: OwnerKindUnknown, Text: "Alex"}, "Alex"},
	}
	for _, c := range cases {
		if got := c.o.Display(); got != c.want {
			t.Errorf("Display(%v) = %q, want %q", c.o.Kind, got, c.want)
		}
	}
}

func TestStatus(t *testing.T) { // TC-CORE-04..08
	today := Date("2026-10-15")
	mk := func(state string, due Date) *Item { return &Item{State: state, Due: Due{Date: due}} }
	cases := []struct {
		name string
		it   *Item
		want Status
	}{
		{"done with past due", mk(StateDone, "2026-09-01"), StatusDone},
		{"past due open", mk(StateOpen, "2026-10-14"), StatusOverdue},
		{"due today is open", mk(StateOpen, "2026-10-15"), StatusOpen},
		{"no due is open", mk(StateOpen, ""), StatusOpen},
		{"future due open", mk(StateOpen, "2026-10-16"), StatusOpen},
	}
	for _, c := range cases {
		if got := c.it.Status(today); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
}

func TestDateParsing(t *testing.T) { // strictness used by TC-CORE-13..17
	for _, s := range []string{"2026-09-05", "2026-02-28", "2028-02-29"} {
		if _, ok := ParseDate(s); !ok {
			t.Errorf("%s should parse", s)
		}
	}
	for _, s := range []string{"2026-02-30", "2026-13-01", "2026-9-5", "", "15/10/2026", "2026-09-05 "} {
		if _, ok := ParseDate(s); ok {
			t.Errorf("%q should not parse", s)
		}
	}
	d := Date("2026-12-31")
	if d.AddDays(1) != "2027-01-01" || d.AddDays(-365) != "2025-12-31" {
		t.Error("AddDays wrong")
	}
	if Date("2026-10-15").DaysSince("2026-09-03") != 42 {
		t.Error("DaysSince wrong")
	}
}

func TestDateJSON(t *testing.T) {
	b, _ := json.Marshal(struct{ D Date }{""})
	if string(b) != `{"D":null}` {
		t.Errorf("empty date should be null, got %s", b)
	}
	var v struct{ D Date }
	if err := json.Unmarshal([]byte(`{"D":"2026-09-01"}`), &v); err != nil || v.D != "2026-09-01" {
		t.Errorf("unmarshal: %v %v", v, err)
	}
	if err := json.Unmarshal([]byte(`{"D":"2026-02-30"}`), &v); err == nil {
		t.Error("invalid date must fail to decode")
	}
}

func TestFlagsClosedSet(t *testing.T) { // TC-CORE-03
	var f Flags
	if err := json.Unmarshal([]byte(`["date_ambiguous","owner_unknown"]`), &f); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`["foo"]`), &f); err == nil {
		t.Error("unknown flag must be rejected")
	}
	if !NewFlags(FlagDateInferred, FlagDateAmbiguous, FlagDateInferred).Has(FlagDateAmbiguous) {
		t.Error("Has")
	}
	got := NewFlags(FlagDateInferred, FlagDateAmbiguous, FlagDateInferred)
	if len(got) != 2 || got[0] != FlagDateAmbiguous {
		t.Errorf("not sorted/unique: %v", got)
	}
	if b, _ := json.Marshal(Flags(nil)); string(b) != "[]" {
		t.Errorf("nil flags should marshal as [], got %s", b)
	}
}

func TestOwnerIdentity(t *testing.T) {
	cases := map[string]Owner{
		"anita desai+rahul mehta":         {Kind: OwnerKindPerson, Names: []string{"Rahul Mehta", "Anita Desai"}},
		"ambiguous:priya nair+priya shah": {Kind: OwnerKindAmbiguous, Candidates: []string{"Priya Shah", "Priya Nair"}},
		"group":                           {Kind: OwnerKindGroup, Text: "Team"},
		"unassigned":                      {Kind: OwnerKindUnassigned},
		"unknown:alex":                    {Kind: OwnerKindUnknown, Text: " Alex "},
	}
	for want, o := range cases {
		if got := o.Identity(); got != want {
			t.Errorf("identity %q != %q", got, want)
		}
	}
}
