package people

import (
	"reflect"
	"testing"

	"actiontrack/internal/core/model"
)

var corpusRoster = []string{"Anita Desai", "Karan Joshi", "Lena Fischer", "Meera Iyer", "Priya Nair", "Priya Shah", "Rahul Mehta", "Rahul Verma", "Sam Okafor"}

func TestRoster(t *testing.T) { // TC-CORE-18, 19
	notes := []model.NoteRecord{
		{Path: "b", Attendees: []string{"Priya Nair", " priya nair ", "Sam Okafor"}},
		{Path: "a", Attendees: []string{"Anita Desai", "Priya Nair,", "Rahul Mehta"}},
	}
	got := Roster(notes)
	want := []string{"Anita Desai", "Priya Nair", "Rahul Mehta", "Sam Okafor"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
}

func TestMatch(t *testing.T) { // TC-CORE-20..25
	cases := []struct {
		token string
		cands []string
		want  []string
	}{
		{"Priya Nair", corpusRoster, []string{"Priya Nair"}},
		{"Priya N.", corpusRoster, []string{"Priya Nair"}},
		{"Priya S", corpusRoster, []string{"Priya Shah"}},
		{"priya n.", corpusRoster, []string{"Priya Nair"}},
		{"Priya", corpusRoster, []string{"Priya Nair", "Priya Shah"}},
		{"Rahul", []string{"Rahul Verma", "Priya Shah"}, []string{"Rahul Verma"}},
		{"@anita:", corpusRoster, []string{"Anita Desai"}},
		{"Alex", corpusRoster, nil},
		{"RAHUL mehta", corpusRoster, []string{"Rahul Mehta"}},
	}
	for _, c := range cases {
		got := Match(c.token, c.cands)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Match(%q) = %v want %v", c.token, got, c.want)
		}
	}
}

func TestKeywords(t *testing.T) { // TC-CORE-26
	for _, k := range []string{"Everyone", "TEAM", "all"} {
		if !IsGroupKeyword(k) {
			t.Errorf("%s should be a group keyword", k)
		}
	}
	for _, k := range []string{"Someone", "TBD", "owner", "nobody"} {
		if !IsUnassignedKeyword(k) {
			t.Errorf("%s should be an unassigned keyword", k)
		}
	}
	if IsGroupKeyword("Sam") || IsUnassignedKeyword("Sam") {
		t.Error("Sam is not a keyword")
	}
}

func TestLookupPerson(t *testing.T) { // TC-CORE-27..29
	if r := LookupPerson("rahul mehta", corpusRoster); r.Kind != FoundPerson || r.Name != "Rahul Mehta" {
		t.Errorf("unique: %+v", r)
	}
	if r := LookupPerson("Priya", corpusRoster); r.Kind != FoundAmbiguous || len(r.Candidates) != 2 {
		t.Errorf("ambiguous: %+v", r)
	}
	if r := LookupPerson("Bob", corpusRoster); r.Kind != FoundNone {
		t.Errorf("none: %+v", r)
	}
	if r := LookupPerson("group", corpusRoster); r.Kind != FoundGroup {
		t.Errorf("group: %+v", r)
	}
	if r := LookupPerson("unassigned", corpusRoster); r.Kind != FoundUnassigned {
		t.Errorf("unassigned: %+v", r)
	}
	if r := LookupPerson("Everyone", corpusRoster); r.Kind != FoundGroup {
		t.Errorf("everyone: %+v", r)
	}
}
