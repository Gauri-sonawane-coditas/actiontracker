package list

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	width func() int
}

func newH(t *testing.T) *h {
	return &h{t: t, store: filepath.Join(t.TempDir(), "s", "store.json")}
}

func (x *h) run(args ...string) (int, string, string) {
	root := cli.NewRoot("actiontrack", "test")
	root.Register(Command())
	var o, e bytes.Buffer
	full := append([]string{"--store", x.store}, args...)
	code := root.Execute(full, cli.Options{Stdout: &o, Stderr: &e, Getenv: func(string) string { return "" },
		Now: func() time.Time { return time.Date(2026, 10, 15, 9, 0, 0, 0, time.Local) }, TermWidth: x.width})
	return code, o.String(), e.String()
}

func (x *h) save(items ...model.Item) {
	d := model.NewData()
	for i := range items {
		if items[i].ID == 0 {
			items[i].ID = i + 1
		}
		if items[i].State == "" {
			items[i].State = model.StateOpen
		}
		if len(items[i].Occurrences) == 0 {
			items[i].Occurrences = []model.Occurrence{{File: "/n/2026-09-01-x.md", Meeting: model.Meeting{Title: "X", Date: "2026-09-01"}}}
		}
		if items[i].ID >= d.NextID {
			d.NextID = items[i].ID + 1
		}
	}
	d.Items = items
	if _, err := store.Save(x.store, d); err != nil {
		x.t.Fatal(err)
	}
}

func person(names ...string) model.Owner {
	return model.Owner{Kind: model.OwnerKindPerson, Text: names[0], Names: names}
}

func item(id int, owner model.Owner, desc string, due model.Date) model.Item {
	return model.Item{ID: id, Owner: owner, Description: desc, Due: model.Due{Date: due}, Key: fmt.Sprint(id)}
}

func TestMissingAndEmptyStore(t *testing.T) { // TC-LST-003
	x := newH(t)
	c, out, er := x.run("list")
	if c != 0 || !strings.Contains(out, "No action items match.") || !strings.Contains(er, "no items stored; run 'actiontrack ingest <folder>' first") {
		t.Errorf("%d %q %q", c, out, er)
	}
	if store.Exists(x.store) || store.Exists(filepath.Dir(x.store)) {
		t.Error("list must not create the store")
	}
}

func TestCorruptStore(t *testing.T) { // TC-LST-004
	x := newH(t)
	os.MkdirAll(filepath.Dir(x.store), 0o755)
	os.WriteFile(x.store, []byte(`{"schema_version": 1, "next_id": 2, "notes": [`), 0o644)
	if c, _, er := x.run("list"); c != 1 || !strings.Contains(er, x.store) {
		t.Errorf("%d %s", c, er)
	}
}

func TestArgumentErrors(t *testing.T) { // TC-LST-005, 034, 043, 045, 092
	x := newH(t)
	x.save(item(1, person("Sam Okafor"), "a", "2026-09-01"))
	for _, a := range [][]string{
		{"list", "foo"}, {"list", "--bogus"}, {"list", "--owner"}, {"list", "--status"}, {"list", "--due-before"},
		{"list", "--status", "pending"}, {"list", "--status", "Open"}, {"list", "--status", ""},
		{"list", "--due-before", "2026-13-01"}, {"list", "--due-before", "2026-02-30"}, {"list", "--due-before", "next week"},
		{"list", "--due-before", "2026-9-5"}, {"list", "--due-before", ""}, {"list", "--today", "15-10-2026"},
	} {
		if c, _, er := x.run(a...); c != 2 || !strings.HasPrefix(er, "error:") {
			t.Errorf("%v: exit %d, %q", a, c, er)
		}
	}
	_, _, er := x.run("list", "--status", "pending")
	if !strings.Contains(er, "open, done or overdue") {
		t.Errorf("message: %s", er)
	}
}

func TestReadOnlyAndLockFree(t *testing.T) { // TC-LST-006
	x := newH(t)
	x.save(item(1, person("Sam Okafor"), "a", "2026-09-01"))
	rel, err := store.Lock(x.store)
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	before, _ := os.ReadFile(x.store)
	start := time.Now()
	c, out, _ := x.run("list")
	after, _ := os.ReadFile(x.store)
	if c != 0 || !strings.Contains(out, "Sam Okafor") || string(before) != string(after) || time.Since(start) > time.Second {
		t.Errorf("%d %q", c, out)
	}
}

func TestOrphanedAndAll(t *testing.T) { // TC-LST-002
	x := newH(t)
	o := item(2, person("Sam Okafor"), "gone", "2026-09-01")
	o.Orphaned = true
	x.save(item(1, person("Sam Okafor"), "here", "2026-09-02"), o)
	_, out, _ := x.run("list")
	if strings.Contains(out, "gone") {
		t.Error("orphaned hidden by default")
	}
	_, out, _ = x.run("list", "--all")
	if !strings.Contains(out, "gone") || !strings.Contains(out, "orphaned") {
		t.Errorf("--all:\n%s", out)
	}
}

func TestOwnerFilterKinds(t *testing.T) { // TC-LST-010..021
	x := newH(t)
	amb := model.Owner{Kind: model.OwnerKindAmbiguous, Text: "Priya", Candidates: []string{"Priya Nair", "Priya Shah"}}
	alex := model.Owner{Kind: model.OwnerKindUnknown, Text: "Alex"}
	collab := item(8, person("Lena Fischer"), "collab", "2026-09-01")
	collab.Collaborators = []string{"Priya Nair"}
	x.save(
		item(1, person("Priya Nair"), "nair task", "2026-09-01"),
		item(2, person("Priya Shah"), "shah task", "2026-09-02"),
		item(3, amb, "ambiguous task", "2026-09-03"),
		item(4, person("Anita Desai", "Rahul Mehta"), "coowned", "2026-09-04"),
		item(5, model.Owner{Kind: model.OwnerKindGroup, Text: "Team"}, "group task", "2026-09-05"),
		item(6, model.Owner{Kind: model.OwnerKindUnassigned, Text: "TBD"}, "unassigned task", ""),
		item(7, alex, "alex task", "2026-09-07"), collab,
	)
	has := func(out, s string) bool { return strings.Contains(out, s) }
	_, out, _ := x.run("list", "--owner", "PRIYA")
	if !has(out, "nair task") || !has(out, "shah task") || !has(out, "ambiguous task") || has(out, "collab") {
		t.Errorf("first name:\n%s", out)
	}
	_, out, _ = x.run("list", "--owner", "Priya Shah")
	if has(out, "nair task") || !has(out, "shah task") || has(out, "ambiguous task") {
		t.Errorf("full name excludes ambiguous:\n%s", out)
	}
	_, out, _ = x.run("list", "--owner", "priya n.")
	if !has(out, "nair task") || has(out, "shah task") || has(out, "ambiguous task") {
		t.Errorf("initial:\n%s", out)
	}
	for _, q := range []string{"Anita", "Rahul Mehta"} {
		if _, out, _ = x.run("list", "--owner", q); !has(out, "coowned") {
			t.Errorf("co-owner %s:\n%s", q, out)
		}
	}
	for _, q := range []string{"group", "everyone", "TEAM"} {
		if _, out, _ = x.run("list", "--owner", q); !has(out, "group task") || has(out, "nair task") {
			t.Errorf("group %s:\n%s", q, out)
		}
	}
	if _, out, _ = x.run("list", "--owner", "unassigned"); !has(out, "unassigned task") || has(out, "group task") {
		t.Errorf("unassigned:\n%s", out)
	}
	_, out, _ = x.run("list", "--owner", "Alex")
	if !has(out, "alex task") || !has(out, "owner!") && !has(out, "Alex") {
		t.Errorf("unknown owner:\n%s", out)
	}
	c, out, er := x.run("list", "--owner", "Bob")
	if c != 0 || strings.TrimSpace(out) != "No action items match." || !has(er, "note: no action items match owner 'Bob'") {
		t.Errorf("no match: %d %q %q", c, out, er)
	}
	// owner matches, other filter empties the result: no note
	c, out, er = x.run("list", "--owner", "Priya Nair", "--status", "done")
	if c != 0 || !has(out, "No action items match.") || has(er, "no action items match owner") {
		t.Errorf("TC-021: %d %q %q", c, out, er)
	}
}

func TestStatusSemantics(t *testing.T) { // TC-LST-030..036
	x := newH(t)
	done := item(3, person("Sam Okafor"), "done past due", "2026-09-01")
	done.State = model.StateDone
	x.save(
		item(1, person("Sam Okafor"), "overdue task", "2026-10-14"),
		item(2, person("Sam Okafor"), "due today", "2026-10-15"),
		done, item(4, person("Sam Okafor"), "no due", ""),
		item(5, person("Sam Okafor"), "future", "2026-10-16"),
	)
	has := func(out, s string) bool { return strings.Contains(out, s) }
	_, out, _ := x.run("list", "--status", "overdue")
	if !has(out, "overdue task") || has(out, "due today") || has(out, "done past due") || has(out, "no due") {
		t.Errorf("overdue:\n%s", out)
	}
	_, out, _ = x.run("list", "--status", "open")
	if has(out, "overdue task") || !has(out, "due today") || !has(out, "no due") || !has(out, "future") || has(out, "done past due") {
		t.Errorf("open:\n%s", out)
	}
	_, out, _ = x.run("list", "--status", "done")
	if !has(out, "done past due") || has(out, "future") {
		t.Errorf("done:\n%s", out)
	}
	_, out, _ = x.run("list", "--today", "2026-10-14", "--status", "overdue")
	if has(out, "overdue task") { // due == today is open
		t.Errorf("due today is not overdue:\n%s", out)
	}
	_, out, _ = x.run("list", "--today", "2027-01-01", "--status", "overdue")
	if has(out, "done past due") || has(out, "no due") {
		t.Errorf("done and no-due never overdue:\n%s", out)
	}
}

func TestDueBefore(t *testing.T) { // TC-LST-040..044
	x := newH(t)
	d := item(3, person("Sam Okafor"), "done earlier", "2026-09-08")
	d.State = model.StateDone
	x.save(item(1, person("Sam Okafor"), "before", "2026-09-09"), item(2, person("Sam Okafor"), "exact", "2026-09-10"),
		d, item(4, person("Sam Okafor"), "nodue", ""), item(5, person("Sam Okafor"), "tomorrowish", "2026-10-15"))
	has := func(out, s string) bool { return strings.Contains(out, s) }
	_, out, _ := x.run("list", "--due-before", "2026-09-10")
	if !has(out, "before") || has(out, "exact") || !has(out, "done earlier") || has(out, "nodue") {
		t.Errorf("strict and inclusive of done:\n%s", out)
	}
	_, out, _ = x.run("list", "--due-before", "today")
	if has(out, "tomorrowish") || !has(out, "exact") {
		t.Errorf("today keyword:\n%s", out)
	}
	_, out, _ = x.run("list", "--due-before", "tomorrow")
	if !has(out, "tomorrowish") {
		t.Errorf("tomorrow keyword:\n%s", out)
	}
}

func TestCombinedAndEmpty(t *testing.T) { // TC-LST-050..052
	x := newH(t)
	x.save(item(1, person("Sam Okafor"), "a", ""))
	c, out, _ := x.run("list", "--status", "overdue", "--owner", "Sam")
	if c != 0 || out != "No action items match.\n" {
		t.Errorf("%d %q", c, out)
	}
	c, out, _ = x.run("list", "--status", "overdue", "--json")
	if c != 0 || out != "[]\n" {
		t.Errorf("%d %q", c, out)
	}
}

func TestSortOrder(t *testing.T) { // TC-LST-060..063
	x := newH(t)
	doneLater := item(6, person("Sam Okafor"), "done later", "2026-12-01")
	doneLater.State = model.StateDone
	x.save(
		item(1, person("Sam Okafor"), "nodue-a", ""),
		item(2, person("Sam Okafor"), "future-nov", "2026-11-01"),
		item(3, person("Sam Okafor"), "overdue-b", "2026-09-05"),
		item(4, person("Sam Okafor"), "overdue-a", "2026-09-05"),
		item(5, person("Sam Okafor"), "overdue-old", "2026-09-01"),
		doneLater,
		item(7, person("Sam Okafor"), "nodue-b", ""),
	)
	_, out, _ := x.run("list", "--wide")
	var order []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
		order = append(order, strings.Fields(l)[0])
	}
	want := "5 3 4 2 6 1 7" // overdue by due then ID; then dated (open Nov before done Dec); then no-due by ID
	if strings.Join(order, " ") != want {
		t.Errorf("order %v want %s", order, want)
	}
}

func TestTableContent(t *testing.T) { // TC-LST-070..075
	x := newH(t)
	flagged := item(1, model.Owner{Kind: model.OwnerKindAmbiguous, Text: "Rahul", Candidates: []string{"Rahul Mehta", "Rahul Verma"}}, "ambiguous one", "")
	flagged.Flags = model.NewFlags(model.FlagOwnerAmbiguous, model.FlagDateUnresolved, model.FlagDateAmbiguous)
	flagged.Occurrences = []model.Occurrence{{File: "/n/untitled.md", Meeting: model.Meeting{}}}
	approx := item(2, person("Meera Iyer"), "approx", "2026-10-09")
	approx.Flags = model.NewFlags(model.FlagDateInferred, model.FlagOwnerInferredFromRoster)
	quiet := item(3, person("Sam Okafor"), "quiet", "2026-12-01")
	quiet.Flags = model.NewFlags(model.FlagOwnerInferredFromRoster)
	merged := item(4, person("Anita Desai", "Rahul Mehta"), "latest source", "2026-09-24")
	merged.Occurrences = []model.Occurrence{
		{File: "/n/2026-09-15-a.md", Meeting: model.Meeting{Date: "2026-09-15"}},
		{File: "/n/2026-09-22-b.md", Meeting: model.Meeting{Date: "2026-09-22"}},
	}
	grp := item(5, model.Owner{Kind: model.OwnerKindGroup, Text: "Everyone"}, "group", "")
	un := item(6, model.Owner{Kind: model.OwnerKindUnassigned}, "unassigned", "")
	x.save(flagged, approx, quiet, merged, grp, un)
	_, out, _ := x.run("list", "--wide")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if strings.Join(strings.Fields(lines[0]), " ") != "ID Status Owner Task Due Source Flags" {
		t.Errorf("header: %q", lines[0])
	}
	row := func(id string) string {
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, id+" ") {
				return l
			}
		}
		t.Fatalf("no row %s in\n%s", id, out)
		return ""
	}
	if r := row("1"); !strings.Contains(r, "Rahul Mehta / Rahul Verma") || !strings.Contains(r, "unknown untitled.md") || !strings.HasSuffix(r, "owner? date?") {
		t.Errorf("flagged row: %q", r)
	}
	if r := row("2"); !strings.HasSuffix(r, "date~") {
		t.Errorf("approx row: %q", r)
	}
	if r := row("3"); strings.Contains(r, "owner") || strings.HasSuffix(r, " ") {
		t.Errorf("roster-inferred has no marker: %q", r)
	}
	if r := row("4"); !strings.Contains(r, "Anita Desai & Rahul Mehta") || !strings.Contains(r, "2026-09-22 2026-09-22-b.md") {
		t.Errorf("co-owned/source: %q", r)
	}
	if r := row("5"); !strings.Contains(r, "Everyone") || !strings.Contains(r, " -  ") {
		t.Errorf("group/due dash: %q", r)
	}
	if r := row("6"); !strings.Contains(r, "(unassigned)") {
		t.Errorf("unassigned: %q", r)
	}
}

func TestTruncation(t *testing.T) { // TC-LST-076..079
	x := newH(t)
	long := strings.Repeat("word ", 40)
	it := item(1, person("Sam Ok"), long, "2026-09-01")
	it.Occurrences = []model.Occurrence{{File: "/n/a.md", Meeting: model.Meeting{Date: "2026-09-01"}}}
	multi := item(2, person("Sam Ok"), strings.Repeat("é—x ", 40), "2026-09-02")
	multi.Occurrences = it.Occurrences
	x.save(it, multi)
	_, out, _ := x.run("list")
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if n := len([]rune(l)); n > 80 {
			t.Errorf("line over 80 columns (%d): %q", n, l)
		}
	}
	if !strings.Contains(out, "…") {
		t.Error("truncated task must end with an ellipsis")
	}
	for _, l := range strings.Split(out, "\n") {
		if !utf8Valid(l) {
			t.Errorf("invalid UTF-8: %q", l)
		}
	}
	_, out, _ = x.run("list", "--wide")
	if strings.Contains(out, "…") || !strings.Contains(out, strings.TrimSpace(long)) {
		t.Error("--wide must not truncate")
	}
	x.width = func() int { return 120 }
	_, out, _ = x.run("list")
	max := 0
	for _, l := range strings.Split(out, "\n") {
		if n := len([]rune(l)); n > max {
			max = n
		}
	}
	if max > 120 || max <= 80 {
		t.Errorf("terminal width 120 should be used (longest line %d)", max)
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "\uFFFD") == s }

func TestJSONShape(t *testing.T) { // TC-LST-080..084
	x := newH(t)
	it := item(1, person("Sam Okafor"), "no due", "")
	it.Flags = model.NewFlags(model.FlagOwnerInferredFromRoster)
	x.save(it, item(2, person("Sam Okafor"), "past", "2026-10-14"))
	c, out, _ := x.run("list", "--json")
	if c != 0 {
		t.Fatal(out)
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) != 2 {
		t.Fatalf("%v\n%s", err, out)
	}
	// member order: decode keys in sequence
	dec := json.NewDecoder(strings.NewReader(out))
	var keys []string
	dec.Token()
	dec.Token()
	for dec.More() {
		tk, _ := dec.Token()
		if s, ok := tk.(string); ok {
			keys = append(keys, s)
		}
		if len(keys) > 14 {
			break
		}
		var skip json.RawMessage
		if dec.More() {
			dec.Decode(&skip)
		}
	}
	wantKeys := []string{"id", "key", "status", "state", "owner", "collaborators", "description", "due", "flags", "orphaned", "completion", "overrides", "occurrences", "created", "updated"}
	for i, k := range keys {
		if i < len(wantKeys) && k != wantKeys[i] {
			t.Errorf("member %d = %s, want %s", i, k, wantKeys[i])
		}
	}
	first := arr[0]
	if first["id"].(float64) != 2 || first["status"] != "overdue" { // overdue sorts first
		t.Errorf("order/status: %v", first["status"])
	}
	second := arr[1]
	due := second["due"].(map[string]any)
	if due["date"] != nil || second["completion"] != nil || second["flags"].([]any)[0] != "owner_inferred_from_roster" {
		t.Errorf("null/flag conventions: %v", second)
	}
	_, out, _ = x.run("list", "--json", "--today", "2026-10-13")
	json.Unmarshal([]byte(out), &arr)
	for _, a := range arr {
		if a["id"].(float64) == 2 && (a["status"] != "open" || a["state"] != "open") {
			t.Errorf("status follows Today: %v", a["status"])
		}
	}
}

func TestPerformance10k(t *testing.T) { // TC-LST-090, 091
	if testing.Short() || raceEnabled {
		t.Skip("timing test: skipped in short mode and under -race")
	}
	x := newH(t)
	var items []model.Item
	for i := 1; i <= 10000; i++ {
		due := model.Date(fmt.Sprintf("2026-%02d-%02d", 1+i%12, 1+i%28))
		items = append(items, item(i, person(fmt.Sprintf("Person%d Name", i%50)), fmt.Sprintf("task number %d", i), due))
	}
	x.save(items...)
	start := time.Now()
	c, out1, _ := x.run("list", "--owner", "Person3", "--status", "overdue")
	if c != 0 {
		t.Fatal(out1)
	}
	_, all1, _ := x.run("list")
	el := time.Since(start)
	if el > 2*time.Second { // two commands, 1 s budget each
		t.Errorf("took %v", el)
	}
	_, all2, _ := x.run("list")
	if all1 != all2 {
		t.Error("output must be deterministic")
	}
}
