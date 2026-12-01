package followup

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/cli"
	"actiontrack/internal/core/config"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
	"actiontrack/internal/core/store"
)

type h struct {
	t     *testing.T
	store string
	cfg   string
	today string
}

func newH(t *testing.T) *h {
	x := &h{t: t, store: filepath.Join(t.TempDir(), "s", "store.json"), today: "2026-10-15"}
	x.config(`{"email":{"domain":"example.com"}}`)
	return x
}

func (x *h) config(body string) {
	x.cfg = filepath.Join(x.t.TempDir(), "config.json")
	os.WriteFile(x.cfg, []byte(body), 0o644)
}

func (x *h) run(args ...string) (int, string, string) {
	root := cli.NewRoot("actiontrack", "test")
	root.Register(Command())
	var o, e bytes.Buffer
	full := []string{"--store", x.store, "--today", x.today, "--config", x.cfg}
	code := root.Execute(append(full, args...), cli.Options{Stdout: &o, Stderr: &e, Getenv: func(string) string { return "" },
		Now: func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) }})
	return code, o.String(), e.String()
}

func person(n ...string) model.Owner {
	return model.Owner{Kind: model.OwnerKindPerson, Text: n[0], Names: n}
}

func mk(id int, o model.Owner, desc string, due model.Date, title, date string) model.Item {
	return model.Item{ID: id, Key: desc, Owner: o, Description: desc, Due: model.Due{Date: due}, State: model.StateOpen,
		Occurrences: []model.Occurrence{{File: "/n/a.md", Meeting: model.Meeting{Title: title, Date: model.Date(date)}}}}
}

func (x *h) seed(roster []string, items ...model.Item) {
	d := model.NewData()
	d.Notes = []model.NoteRecord{{Path: "/n/a.md", Attendees: roster}}
	d.Items = items
	for _, it := range items {
		if it.ID >= d.NextID {
			d.NextID = it.ID + 1
		}
	}
	if _, err := store.Save(x.store, d); err != nil {
		x.t.Fatal(err)
	}
}

var roster = []string{"Rahul Mehta", "Rahul Verma", "Priya Nair", "Priya Shah", "Karan Joshi", "Lena Fischer", "Anita Desai", "Sam Okafor"}

func TestOwnerResolution(t *testing.T) { // TC-FUP-001..007
	x := newH(t)
	x.seed(roster, mk(1, person("Rahul Mehta"), "fix it", "2026-09-23", "Standup", "2026-09-01"),
		mk(2, person("Karan Joshi"), "ship it", "2026-09-23", "Standup", "2026-09-01"))
	for _, n := range []string{"rahul MEHTA", "Karan"} {
		if c, out, er := x.run("followup", n); c != 0 || !strings.Contains(out, "To: ") {
			t.Errorf("%s: %d %q %q", n, c, out, er)
		}
	}
	c, out, er := x.run("followup", "Priya")
	if c != 4 || out != "" || !strings.Contains(er, "owner 'Priya' is ambiguous: Priya Nair, Priya Shah. Use the full name.") {
		t.Errorf("ambiguous: %d %q %q", c, out, er)
	}
	if c, _, er = x.run("followup", "Rahul"); c != 4 || !strings.Contains(er, "Rahul Mehta, Rahul Verma") {
		t.Errorf("Rahul: %d %s", c, er)
	}
	if c, _, er = x.run("followup", "Bob"); c != 3 || !strings.Contains(er, "Known people: ") {
		t.Errorf("unknown: %d %s", c, er)
	}
	for _, k := range []string{"Everyone", "team", "unassigned", "TBD"} {
		if c, _, er = x.run("followup", k); c != 2 || !strings.Contains(er, "one person") {
			t.Errorf("%s: %d %s", k, c, er)
		}
	}
	for _, a := range [][]string{{"followup"}, {"followup", "Rahul", "Mehta"}, {"followup", "X", "--record-draft"}, {"followup", "X", "--all"}, {"followup", "X", "--out"}} {
		if c, _, _ = x.run(a...); c != 2 {
			t.Errorf("%v: %d", a, c)
		}
	}
	y := newH(t) // person known only as an unresolved owner name -> exit 3 (TC-FUP-008)
	y.seed(roster, mk(1, model.Owner{Kind: model.OwnerKindUnknown, Text: "Alex"}, "x", "2026-09-01", "T", "2026-09-01"))
	if c, _, _ := y.run("followup", "Alex"); c != 3 {
		t.Errorf("unknown owner: %d", c)
	}
}

func TestSelectionRules(t *testing.T) { // TC-FUP-011..014
	x := newH(t)
	orph := mk(5, person("Sam Okafor"), "orphaned", "2026-09-01", "T", "2026-09-01")
	orph.Orphaned = true
	done := mk(6, person("Sam Okafor"), "finished", "2026-09-01", "T", "2026-09-01")
	done.State = model.StateDone
	collab := mk(7, person("Lena Fischer"), "collab task", "2026-09-01", "T", "2026-09-01")
	collab.Collaborators = []string{"Sam Okafor"}
	x.seed(roster,
		mk(1, person("Sam Okafor", "Anita Desai"), "coowned", "2026-09-02", "T", "2026-09-01"),
		mk(2, model.Owner{Kind: model.OwnerKindGroup, Text: "Everyone"}, "group", "2026-09-02", "T", "2026-09-01"),
		mk(3, model.Owner{Kind: model.OwnerKindUnassigned}, "nobody's", "2026-09-02", "T", "2026-09-01"),
		mk(4, person("Sam Okafor"), "mine", "2026-09-03", "T", "2026-09-01"), orph, done, collab)
	_, out, _ := x.run("followup", "Sam Okafor")
	for _, want := range []string{"Coowned (with Anita Desai)", "Mine"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"Group", "Nobody's", "Orphaned", "Finished", "Collab task"} {
		if strings.Contains(out, bad) {
			t.Errorf("must not include %q:\n%s", bad, out)
		}
	}
	_, out, _ = x.run("followup", "Anita Desai")
	if !strings.Contains(out, "Coowned (with Sam Okafor)") {
		t.Errorf("co-owner sees the item too:\n%s", out)
	}
}

func TestSectionsAndOrdering(t *testing.T) { // TC-FUP-015..017, 021, 022
	x := newH(t)
	x.today = "2026-09-20"
	x.seed(roster,
		mk(1, person("Sam Okafor"), "later open", "2026-09-30", "T", "2026-09-01"),
		mk(2, person("Sam Okafor"), "no due", "", "T", "2026-09-01"),
		mk(3, person("Sam Okafor"), "overdue two", "2026-09-18", "T", "2026-09-01"),
		mk(4, person("Sam Okafor"), "overdue one", "2026-09-19", "T", "2026-09-01"),
		mk(5, person("Sam Okafor"), "same day b", "2026-09-30", "T", "2026-09-01"),
		mk(6, person("Sam Okafor"), "overdue tie", "2026-09-18", "T", "2026-09-01"))
	c, out, _ := x.run("followup", "Sam Okafor")
	if c != 0 || !strings.Contains(out, "Subject: Follow-up: your open action items (3 overdue)") {
		t.Fatalf("%d\n%s", c, out)
	}
	order := []string{"Overdue\n", "#3 Overdue two", "#6 Overdue tie", "#4 Overdue one", "\nOpen\n", "#1 Later open", "#5 Same day b", "#2 No due"}
	last := -1
	for _, s := range order {
		i := strings.Index(out, s)
		if i < 0 || i < last {
			t.Errorf("order broken at %q:\n%s", s, out)
		}
		last = i
	}
	if !strings.Contains(out, "due 2026-09-18 (2 days overdue)") || !strings.Contains(out, "due 2026-09-19 (1 day overdue)") || !strings.Contains(out, "#2 No due: no due date, T, 2026-09-01") {
		t.Errorf("day counts / no due:\n%s", out)
	}
	x.today = "2026-09-01" // nothing overdue: no parenthesis in the subject
	_, out, _ = x.run("followup", "Sam Okafor")
	if !strings.Contains(out, "Subject: Follow-up: your open action items\n") {
		t.Errorf("subject:\n%s", out)
	}
}

func TestAmbiguousItems(t *testing.T) { // TC-FUP-018, 019
	x := newH(t)
	amb := func(id int, desc string, due model.Date) model.Item {
		return mk(id, model.Owner{Kind: model.OwnerKindAmbiguous, Text: "Rahul", Candidates: []string{"Rahul Mehta", "Rahul Verma"}}, desc, due, "Team standup", "2026-09-23")
	}
	x.seed(roster, mk(1, person("Rahul Mehta"), "own task", "2026-09-30", "T", "2026-09-01"), amb(2, "rebase", "2026-09-24"), amb(3, "review pr", "2026-10-08"))
	c, out, er := x.run("followup", "Rahul Mehta")
	if c != 0 || strings.Contains(out, "Rebase") || !strings.Contains(er, "warning: 2 item(s) may also belong to Rahul Mehta (IDs 2, 3); use --include-ambiguous") {
		t.Errorf("held back: %d\n%s\n%s", c, out, er)
	}
	c, out, er = x.run("followup", "Rahul Mehta", "--include-ambiguous")
	if c != 0 || strings.Contains(er, "warning") {
		t.Fatalf("%d %s", c, er)
	}
	i1, i2, i3 := strings.Index(out, "Overdue\n"), strings.Index(out, "Please confirm whether these are yours\n"), strings.Index(out, "Could you reply")
	if !(i1 >= 0 && i1 < i2 && i2 < i3) || !strings.Contains(out, "#2 Rebase (could also be Rahul Verma): due 2026-09-24 (21 days overdue), Team standup, 2026-09-23") ||
		strings.Index(out, "#2 Rebase") > strings.Index(out, "#3 Review pr") {
		t.Errorf("ambiguous section:\n%s", out)
	}
	if !strings.Contains(out, "Subject: Follow-up: your open action items (1 overdue)") { // ambiguous never counted... own task is overdue
		t.Errorf("subject:\n%s", out)
	}
	_, js, _ := x.run("followup", "Rahul Mehta", "--include-ambiguous", "--json")
	var p Payload
	json.Unmarshal([]byte(js), &p)
	if len(p.ItemIDs) != 3 || p.ItemIDs[0] != 1 || p.ItemIDs[2] != 3 || len(p.Warnings) != 0 {
		t.Errorf("payload: %+v", p)
	}
}

func TestNoItems(t *testing.T) { // TC-FUP-030, 031
	x := newH(t)
	x.config(`{}`) // no domain: not needed when nothing is sent
	done := mk(1, person("Lena Fischer"), "all done", "2026-09-01", "T", "2026-09-01")
	done.State = model.StateDone
	x.seed(roster, done)
	c, out, er := x.run("followup", "Lena Fischer")
	if c != 0 || out != "No open items for Lena Fischer; no draft created.\n" || strings.Contains(er, "error") {
		t.Errorf("%d %q %q", c, out, er)
	}
	p := filepath.Join(t.TempDir(), "p.json")
	c, out, _ = x.run("followup", "Lena Fischer", "--json", "--out", p)
	if c != 0 || out != "null\n" {
		t.Errorf("json: %d %q", c, out)
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("--out must not create a file when there is no payload")
	}
}

func TestItemLineVariants(t *testing.T) { // TC-FUP-023..027, 029
	x := newH(t)
	approx := mk(1, person("Meera Iyer"), "chase Orbit Labs", "2026-10-09", "Sales pipeline", "2026-10-03")
	approx.Flags = model.NewFlags(model.FlagDateInferred)
	approx.Due.Flags = model.NewFlags(model.FlagDateInferred)
	today := mk(2, person("Meera Iyer"), "propose the rotation", "2026-10-15", "Offsite", "2026-09-30")
	today.Flags = model.NewFlags(model.FlagDateApproximate)
	today.Due.Flags = today.Flags
	unknown := mk(3, person("Meera Iyer"), "chase the vendor", "", "untitled", "")
	x.seed(append(roster, "Meera Iyer"), approx, today, unknown)
	_, out, _ := x.run("followup", "Meera Iyer")
	for _, want := range []string{
		"#1 Chase Orbit Labs: due 2026-10-09 (approx.) (6 days overdue), Sales pipeline, 2026-10-03",
		"#2 Propose the rotation: due 2026-10-15 (approx.), Offsite, 2026-09-30",
		"#3 Chase the vendor: no due date, untitled, date unknown",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing line %q in\n%s", want, out)
		}
	}
}

func TestAddressDerivation(t *testing.T) { // TC-FUP-040..047
	cfg := func(domain, tpl string, ov map[string]string) *config.Config {
		c := config.Defaults()
		c.EmailDomain = domain
		if tpl != "" {
			c.EmailAddressTemplate = tpl
		}
		for k, v := range ov {
			c.EmailOverrides[k] = v
		}
		return c
	}
	ok := []struct{ name, domain, tpl, want string }{
		{"Rahul Mehta", "example.com", "", "rahul.mehta@example.com"},
		{"Rahul Mehta", "example.com", "{last}.{first}@{domain}", "mehta.rahul@example.com"},
		{"José O'Brien", "example.com", "", "jose.obrien@example.com"},
		{"Mary van der Berg", "example.com", "", "mary.vanderberg@example.com"},
		{"Anne-Marie Smith-Jones", "example.com", "", "anne-marie.smith-jones@example.com"},
		{"Zoë Müller", "example.com", "", "zoe.muller@example.com"},
		{"Cher", "example.com", "{first}@{domain}", "cher@example.com"},
	}
	for _, c := range ok {
		got, _, err := deriveAddress(c.name, cfg(c.domain, c.tpl, nil))
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v want %q", c.name, got, err, c.want)
		}
	}
	got, src, err := deriveAddress("Rahul Mehta", cfg("", "", map[string]string{"rahul  mehta": "rm@corp.example"}))
	if err != nil || got != "rm@corp.example" || src != "email.overrides" {
		t.Errorf("override without domain: %q %q %v", got, src, err)
	}
	bad := []struct {
		name string
		cfg  *config.Config
		code int
		msg  string
	}{
		{"Rahul Mehta", cfg("", "", nil), 2, "email domain not configured"},
		{"Rahul Mehta", cfg("example.com", "{first}.{surname}@{domain}", nil), 2, "{surname}"},
		{"Cher", cfg("example.com", "", nil), 3, "cannot derive an address for 'Cher': no surname"},
		{"Rahul Mehta", cfg("", "", map[string]string{"Rahul Mehta": "not an address"}), 2, "email.overrides"},
		{"Rahul Mehta", cfg("", "", map[string]string{"Rahul Mehta": "a@b@c"}), 2, "invalid address"},
	}
	for _, b := range bad {
		_, _, err := deriveAddress(b.name, b.cfg)
		if err == nil || errs.ExitCode(err) != b.code || !strings.Contains(err.Error(), b.msg) {
			t.Errorf("%s: %v (code %d), want code %d containing %q", b.name, err, errs.ExitCode(err), b.code, b.msg)
		}
	}
}

func TestAddressErrorsThroughCommand(t *testing.T) { // TC-FUP-043, 046
	x := newH(t)
	x.config(`{}`)
	x.seed(roster, mk(1, person("Rahul Mehta"), "t", "2026-09-01", "T", "2026-09-01"))
	if c, out, er := x.run("followup", "Rahul Mehta"); c != 2 || out != "" || !strings.Contains(er, "email domain not configured") {
		t.Errorf("%d %q %q", c, out, er)
	}
	x.config(`{"email":{"domain":"example.com"}}`)
	x.seed(append(roster, "Cher"), mk(1, person("Cher"), "t", "2026-09-01", "T", "2026-09-01"))
	if c, _, er := x.run("followup", "Cher"); c != 3 || !strings.Contains(er, "no surname") {
		t.Errorf("%d %q", c, er)
	}
}

func TestOutputModes(t *testing.T) { // TC-FUP-050..056
	x := newH(t)
	x.seed(roster, mk(1, person("Rahul Mehta"), "fix it", "2026-09-23", "Standup", "2026-09-01"))
	c, out, er := x.run("followup", "Rahul Mehta")
	if c != 0 || !strings.HasPrefix(out, "To: rahul.mehta@example.com\nSubject: Follow-up: your open action items (1 overdue)\n\nHi Rahul,\n") ||
		!strings.HasSuffix(out, "Thanks\n") || !strings.Contains(er, "info: nothing was sent. This is a draft payload for review.") {
		t.Errorf("preview: %d\n%s\n%s", c, out, er)
	}
	_, js, er := x.run("followup", "Rahul Mehta", "--json")
	var p Payload
	if err := json.Unmarshal([]byte(js), &p); err != nil || p.To != "rahul.mehta@example.com" || len(p.ItemIDs) != 1 || p.Warnings == nil || strings.Contains(er, "info:") {
		t.Fatalf("json: %v %+v %q", err, p, er)
	}
	if !strings.HasPrefix(js, "{\n  \"to\": ") || strings.Index(js, "\"subject\"") > strings.Index(js, "\"body\"") || strings.Index(js, "\"body\"") > strings.Index(js, "\"item_ids\"") || strings.Index(js, "\"item_ids\"") > strings.Index(js, "\"warnings\"") {
		t.Errorf("member order:\n%s", js)
	}
	if strings.Contains(p.Body, "\r") || !strings.HasSuffix(p.Body, "Thanks") {
		t.Error("body must use \\n line endings and end with Thanks")
	}
	file := filepath.Join(t.TempDir(), "p.json")
	_, out2, _ := x.run("followup", "Rahul Mehta", "--out", file)
	b, _ := os.ReadFile(file)
	if string(b) != js || !strings.HasPrefix(out2, "To: ") {
		t.Errorf("--out must hold the --json document:\n%s\nvs\n%s", b, js)
	}
	x.run("followup", "Rahul Mehta", "--out", file, "--today", "2026-10-30") // replaced atomically
	var p2 Payload
	b, _ = os.ReadFile(file)
	if json.Unmarshal(b, &p2) != nil || p2.Subject == p.Subject && strings.Contains(p2.Body, "42 days") {
		t.Error("the file must be replaced by a complete new document")
	}
	if c, out, er := x.run("followup", "Rahul Mehta", "--out", "/nonexistent/dir/p.json"); c != 1 || out != "" || !strings.Contains(er, "/nonexistent/dir/p.json") {
		t.Errorf("--out failure: %d %q %q", c, out, er)
	}
	// determinism, read-only and lock-free
	before, _ := os.ReadFile(x.store)
	rel, _ := store.Lock(x.store)
	defer rel()
	_, again, _ := x.run("followup", "Rahul Mehta", "--json")
	after, _ := os.ReadFile(x.store)
	if again != js || string(before) != string(after) {
		t.Error("deterministic output; the store is untouched; the writer lock does not block")
	}
	entries, _ := os.ReadDir(filepath.Dir(file))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temp file left: %s", e.Name())
		}
	}
}

func TestCorruptStore(t *testing.T) { // TC-FUP-063
	x := newH(t)
	os.MkdirAll(filepath.Dir(x.store), 0o755)
	os.WriteFile(x.store, []byte(`{"schema_version": 1, `), 0o644)
	if c, _, er := x.run("followup", "Rahul Mehta"); c != 1 || !strings.Contains(er, x.store) {
		t.Errorf("%d %s", c, er)
	}
}

// TC-FUP-061: the agent instructions must carry the six required points.
func TestAgentInstructions(t *testing.T) {
	b, err := os.ReadFile("../../docs/agent/followup-gmail-draft.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	for _, want := range []string{
		"followup \"<full name>\" --json",                // 1 prepare
		"create_draft",                                   // 2 draft only
		"Never send", "send_message", "reply", "forward", // 3 ban
		"| `4` |", "ambiguous", "Unknown person", // 4 exit codes
		"review and send it", "themselves", // 5 report back
		"warnings", "item_ids", // 6 show warnings
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
	skill, err := os.ReadFile("../../.claude/skills/actiontrack-followup/SKILL.md")
	if err != nil {
		t.Fatalf("project skill missing: %v", err)
	}
	for _, want := range []string{"name: actiontrack-followup", "create_draft", "Never", "send_message", "followup \"<full name>\" --json", "get_draft"} {
		if !strings.Contains(string(skill), want) {
			t.Errorf("SKILL.md lacks %q", want)
		}
	}
	claude, _ := os.ReadFile("../../CLAUDE.md")
	if !strings.Contains(string(claude), "create_draft") || !strings.Contains(string(claude), "Never send email") {
		t.Error("CLAUDE.md must repeat the create_draft-only rule")
	}
}
