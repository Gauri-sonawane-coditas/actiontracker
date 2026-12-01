package done

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/model"
	"actiontrack/internal/core/store"
)

type h struct {
	t     *testing.T
	store string
	today string
}

func newH(t *testing.T) *h {
	return &h{t: t, store: filepath.Join(t.TempDir(), "s", "store.json"), today: "2026-10-15"}
}

func (x *h) run(args ...string) (int, string, string) {
	root := cli.NewRoot("actiontrack", "test")
	root.Register(DoneCommand(), AssignCommand())
	var o, e bytes.Buffer
	code := root.Execute(append([]string{"--store", x.store, "--today", x.today}, args...), cli.Options{
		Stdout: &o, Stderr: &e, Getenv: func(string) string { return "" },
		Now: func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) }})
	return code, o.String(), e.String()
}

func (x *h) data() *model.Data {
	d, err := store.Load(x.store)
	if err != nil {
		x.t.Fatal(err)
	}
	return d
}

func (x *h) bytes() string {
	b, _ := os.ReadFile(x.store)
	return string(b)
}

func person(n ...string) model.Owner {
	return model.Owner{Kind: model.OwnerKindPerson, Text: n[0], Names: n}
}

func mk(id int, o model.Owner, desc string, due model.Date, st string) model.Item {
	return model.Item{ID: id, Key: desc, Owner: o, Description: desc, Due: model.Due{Date: due}, State: st,
		Occurrences: []model.Occurrence{{File: "/n/a.md", Meeting: model.Meeting{Title: "T", Date: "2026-09-01"}}}}
}

// seed builds a store with a roster (two Priyas, Karan, Sam, Lena) and items 1..8.
func (x *h) seed() {
	d := model.NewData()
	d.Notes = []model.NoteRecord{{Path: "/n/a.md", Attendees: []string{"Priya Nair", "Priya Shah", "Karan Joshi", "Sam Okafor", "Lena Fischer", "Rahul Mehta"}}}
	amb := model.Owner{Kind: model.OwnerKindAmbiguous, Text: "Rahul", Candidates: []string{"Rahul Mehta", "Rahul Verma"}}
	ambItem := mk(3, amb, "review Anita's PR", "2026-10-08", model.StateOpen)
	ambItem.Flags = model.NewFlags(model.FlagOwnerAmbiguous)
	orph := mk(5, person("Sam Okafor"), "orphaned task", "", model.StateOpen)
	orph.Orphaned = true
	d.Items = []model.Item{
		mk(1, person("Rahul Mehta"), "fix the pagination bug", "2026-09-23", model.StateOpen),
		mk(2, person("Karan Joshi"), "refund affected customers", "", model.StateOpen),
		ambItem,
		mk(4, person("Priya Nair"), "send the revised quote", "2026-09-11", model.StateDone),
		orph,
		mk(6, model.Owner{Kind: model.OwnerKindUnassigned, Text: "Someone"}, "update the CRM notes", "", model.StateOpen),
		mk(7, model.Owner{Kind: model.OwnerKindGroup, Text: "Everyone"}, "review the prototype", "", model.StateOpen),
		mk(8, person("Lena Fischer"), "second", "2026-09-30", model.StateOpen),
	}
	d.NextID = 9
	if _, err := store.Save(x.store, d); err != nil {
		x.t.Fatal(err)
	}
}

func TestDoneMarksItem(t *testing.T) { // TC-DON-001..003
	x := newH(t)
	x.seed()
	c, out, er := x.run("done", "1")
	if c != 0 || out != "#1 marked done: fix the pagination bug\n" {
		t.Fatalf("%d %q %q", c, out, er)
	}
	it := x.data().Item(1)
	if it.State != model.StateDone || it.Completion == nil || it.Completion.Source != "cli" || it.Completion.Date != "2026-10-15" ||
		it.Overrides.Done == nil || it.Overrides.Done.Date != "2026-10-15" || it.Status("2026-10-15") != model.StatusDone {
		t.Errorf("%+v", it)
	}
	if len(it.Occurrences) != 1 || it.Description != "fix the pagination bug" || it.Key != "fix the pagination bug" {
		t.Error("occurrences, key and description must not change")
	}
	x.today = "2026-11-02" // TC-DON-002
	x.run("done", "2")
	if d := x.data().Item(2).Completion.Date; d != "2026-11-02" {
		t.Errorf("--today sets the completion date: %s", d)
	}
}

func TestDoneArgumentErrors(t *testing.T) { // TC-DON-004..007, 012, 013
	x := newH(t)
	x.seed()
	before := x.bytes()
	for _, a := range [][]string{{"done", "abc"}, {"done"}, {"done", "0"}, {"done", "-3"}, {"done", "+5"}, {"done", "2.5"},
		{"done", "99999999999999999999"}, {"done", "1", "abc"}, {"done", ""}} {
		c, out, er := x.run(a...)
		if c != 2 || out != "" || !strings.HasPrefix(er, "error:") {
			t.Errorf("%v: %d %q %q", a, c, out, er)
		}
	}
	if x.bytes() != before {
		t.Error("a bad argument must change nothing, even for the valid IDs")
	}
	if _, _, er := x.run("done", "abc"); !strings.Contains(er, "invalid ID 'abc'") {
		t.Errorf("message: %s", er)
	}
	c, out, _ := x.run("done", "007") // leading zeros are allowed
	if c != 0 || !strings.Contains(out, "#7 marked done") {
		t.Errorf("007: %d %q", c, out)
	}
	_, out, _ = x.run("done", "2", "2")
	if strings.Count(out, "marked done") != 1 {
		t.Errorf("repeated IDs processed once: %q", out)
	}
}

func TestDoneUnknownAndMissingStore(t *testing.T) { // TC-DON-005, 019
	x := newH(t)
	x.seed()
	c, out, er := x.run("done", "99999")
	if c != 3 || out != "" || !strings.Contains(er, "no action item with ID 99999") || !strings.Contains(er, "actiontrack list") {
		t.Errorf("%d %q %q", c, out, er)
	}
	y := newH(t)
	if c, _, er := y.run("done", "1"); c != 3 || !strings.Contains(er, "no action item with ID 1") {
		t.Errorf("missing store: %d %s", c, er)
	}
	if store.Exists(y.store) || store.Exists(filepath.Dir(y.store)) {
		t.Error("nothing must be created")
	}
}

func TestDoneIdempotent(t *testing.T) { // TC-DON-008, 009, 018
	x := newH(t)
	x.seed()
	x.run("done", "1")
	after1 := x.bytes()
	c, out, _ := x.run("done", "1")
	if c != 0 || out != "#1 already done\n" || x.bytes() != after1 {
		t.Errorf("second run: %d %q", c, out)
	}
	// done from a note checkbox: already done, and no override is recorded
	before := x.bytes()
	c, out, _ = x.run("done", "4")
	if c != 0 || out != "#4 already done\n" || x.bytes() != before || x.data().Item(4).Overrides.Done != nil {
		t.Errorf("note-done: %d %q", c, out)
	}
	if _, err := os.Stat(x.store + ".bak"); err == nil {
		if b, _ := os.ReadFile(x.store + ".bak"); strings.Contains(string(b), "\"id\": 9") {
			t.Error("unexpected backup content")
		}
	}
}

func TestDoneSeveral(t *testing.T) { // TC-DON-010, 011
	x := newH(t)
	x.seed()
	c, out, er := x.run("done", "1", "2", "8")
	if c != 0 || out != "#1 marked done: fix the pagination bug\n#2 marked done: refund affected customers\n#8 marked done: second\n" {
		t.Errorf("%d %q %q", c, out, er)
	}
	y := newH(t)
	y.seed()
	c, out, er = y.run("done", "1", "99999", "2")
	if c != 3 || !strings.Contains(out, "#1 marked done") || !strings.Contains(out, "#2 marked done") || !strings.Contains(er, "no action item with ID 99999") {
		t.Errorf("%d %q %q", c, out, er)
	}
	d := y.data()
	if d.Item(1).State != model.StateDone || d.Item(2).State != model.StateDone {
		t.Error("valid IDs are applied and saved even when another is unknown")
	}
	if strings.Contains(out, "error") || strings.Contains(er, "error: \n") {
		t.Error("results on stdout, errors on stderr, no empty error line")
	}
}

func TestDoneOrphanedWarns(t *testing.T) { // TC-DON-014
	x := newH(t)
	x.seed()
	c, out, er := x.run("done", "5")
	if c != 0 || !strings.Contains(out, "#5 marked done") || !strings.Contains(er, "item #5 is orphaned") {
		t.Errorf("%d %q %q", c, out, er)
	}
}

func TestDonePersistenceFailureAndLock(t *testing.T) { // TC-DON-016, 017
	x := newH(t)
	x.seed()
	before := x.bytes()
	if os.Getuid() != 0 {
		dir := filepath.Dir(x.store)
		os.Chmod(dir, 0o555)
		c, out, er := x.run("done", "1")
		os.Chmod(dir, 0o755)
		if c == 0 || out != "" || x.bytes() != before {
			t.Errorf("write failure: %d %q %q", c, out, er)
		}
	}
	old := store.LockWait
	store.LockWait = 200 * time.Millisecond
	defer func() { store.LockWait = old }()
	rel, _ := store.Lock(x.store)
	defer rel()
	c, _, er := x.run("done", "1")
	if c != 1 || !strings.Contains(er, "locked") || x.bytes() != before {
		t.Errorf("lock: %d %q", c, er)
	}
}

func TestAssignResolvesAmbiguous(t *testing.T) { // TC-DON-030, 031, 036, 041
	x := newH(t)
	x.seed()
	c, out, er := x.run("assign", "3", "Rahul Mehta")
	if c != 0 || out != "#3 assigned to Rahul Mehta: review Anita's PR\n" {
		t.Fatalf("%d %q %q", c, out, er)
	}
	it := x.data().Item(3)
	if it.Owner.Display() != "Rahul Mehta" || it.Flags.Has(model.FlagOwnerAmbiguous) || it.Overrides.Owner == nil || it.Overrides.Owner.Name != "Rahul Mehta" {
		t.Errorf("%+v", it)
	}
	if it.Key != "review Anita's PR" || it.Description != "review Anita's PR" || len(it.Occurrences) != 1 || it.Due.Date != "2026-10-08" {
		t.Error("only owner fields may change")
	}
	after := x.bytes()
	c, out, _ = x.run("assign", "3", "Rahul Mehta")
	if c != 0 || out != "#3 already assigned to Rahul Mehta\n" || x.bytes() != after {
		t.Errorf("idempotent: %d %q", c, out)
	}
	if c, out, _ = x.run("assign", "6", "Lena Fischer"); c != 0 || x.data().Item(6).Owner.Display() != "Lena Fischer" {
		t.Errorf("unassigned: %d %q", c, out)
	}
	if c, _, _ = x.run("assign", "2", "Sam Okafor"); c != 0 || x.data().Item(2).Owner.Display() != "Sam Okafor" { // TC-037
		t.Error("reassigning a person-owned item is allowed")
	}
}

func TestAssignNameForms(t *testing.T) { // TC-DON-032..035
	x := newH(t)
	x.seed()
	before := x.bytes()
	c, _, er := x.run("assign", "2", "Priya")
	if c != 4 || !strings.Contains(er, "Priya Nair, Priya Shah") || x.bytes() != before {
		t.Errorf("ambiguous: %d %s", c, er)
	}
	c, _, er = x.run("assign", "2", "Bob")
	if c != 3 || !strings.Contains(er, "no person matches 'Bob'") || !strings.Contains(er, "Known people:") {
		t.Errorf("unknown person: %d %s", c, er)
	}
	for _, k := range []string{"Everyone", "TBD", "unassigned"} {
		if c, _, _ = x.run("assign", "2", k); c != 2 {
			t.Errorf("%s: %d", k, c)
		}
	}
	if c, _, er = x.run("assign", "99999", "Sam Okafor"); c != 3 || !strings.Contains(er, "no action item with ID 99999") {
		t.Errorf("unknown item: %d %s", c, er)
	}
	for _, a := range [][]string{{"assign"}, {"assign", "5"}, {"assign", "abc", "Sam Okafor"}} {
		if c, _, _ = x.run(a...); c != 2 {
			t.Errorf("%v: %d", a, c)
		}
	}
	if x.bytes() != before {
		t.Error("failed assigns must not change the store")
	}
	if c, _, _ = x.run("assign", "2", "Karan"); c != 0 { // unique first name
		t.Error("unique first name")
	}
	if c, out, _ := x.run("assign", "2", "Priya", "Shah"); c != 0 || !strings.Contains(out, "assigned to Priya Shah") { // unquoted
		t.Errorf("unquoted: %d %q", c, out)
	}
}
