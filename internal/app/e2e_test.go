package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/cli"
)

const notesDir = "../../notes"

// harness runs the fully assembled CLI against a private store.
type harness struct {
	t     *testing.T
	store string
	cfg   string
	today string
	width func() int
}

func newHarness(t *testing.T) *harness {
	return &harness{t: t, store: filepath.Join(t.TempDir(), "state", "store.json"), today: "2026-10-15"}
}

// corpus returns a harness whose store already holds the ingested sample notes.
func corpus(t *testing.T) *harness {
	h := newHarness(t)
	if c, out, er := h.run("ingest", notesDir); c != 0 {
		t.Fatalf("ingest failed: %d\n%s\n%s", c, out, er)
	}
	return h
}

func (h *harness) run(args ...string) (int, string, string) {
	h.t.Helper()
	var o, e bytes.Buffer
	full := []string{"--store", h.store, "--today", h.today}
	if h.cfg != "" {
		full = append(full, "--config", h.cfg)
	}
	full = append(full, args...)
	code := Root().Execute(full, cli.Options{Stdout: &o, Stderr: &e, Getenv: func(string) string { return "" },
		Now: func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) }, TermWidth: h.width})
	return code, o.String(), e.String()
}

func (h *harness) writeConfig(body string) {
	h.cfg = filepath.Join(h.t.TempDir(), "config.json")
	if err := os.WriteFile(h.cfg, []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

// row is the subset of the list --json shape the tests need.
type row struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
	State  string `json:"state"`
	Owner  struct {
		Kind       string   `json:"kind"`
		Text       string   `json:"text"`
		Names      []string `json:"names"`
		Candidates []string `json:"candidates"`
	} `json:"owner"`
	Description   string   `json:"description"`
	Collaborators []string `json:"collaborators"`
	Due           struct {
		Date  *string  `json:"date"`
		Flags []string `json:"flags"`
	} `json:"due"`
	Flags      []string `json:"flags"`
	Orphaned   bool     `json:"orphaned"`
	Completion *struct {
		Source string `json:"source"`
		Date   string `json:"date"`
	} `json:"completion"`
	Overrides struct {
		Done  *struct{ Date string } `json:"done"`
		Owner *struct{ Name string } `json:"owner"`
	} `json:"overrides"`
	Occurrences []struct {
		File    string `json:"file"`
		Checked bool   `json:"checked"`
		Meeting struct {
			Title string `json:"title"`
			Date  string `json:"date"`
		} `json:"meeting"`
	} `json:"occurrences"`
}

func (r row) ownerText() string {
	switch r.Owner.Kind {
	case "person":
		return strings.Join(r.Owner.Names, " & ")
	case "ambiguous":
		return strings.Join(r.Owner.Candidates, " / ")
	case "unassigned":
		return "(unassigned)"
	}
	return r.Owner.Text
}

func (r row) due() string {
	if r.Due.Date == nil {
		return ""
	}
	return *r.Due.Date
}

func (h *harness) rows(args ...string) []row {
	h.t.Helper()
	c, out, er := h.run(append([]string{"list", "--json"}, args...)...)
	if c != 0 {
		h.t.Fatalf("list %v failed: %d %s", args, c, er)
	}
	var rs []row
	if err := json.Unmarshal([]byte(out), &rs); err != nil {
		h.t.Fatalf("bad JSON: %v\n%s", err, out)
	}
	return rs
}

func find(t *testing.T, rs []row, owner, desc string) row {
	t.Helper()
	for _, r := range rs {
		if r.ownerText() == owner && strings.Contains(strings.ToLower(r.Description), strings.ToLower(desc)) {
			return r
		}
	}
	t.Fatalf("no row %q / %q", owner, desc)
	return row{}
}

func has(rs []row, owner, desc string) bool {
	for _, r := range rs {
		if r.ownerText() == owner && strings.Contains(strings.ToLower(r.Description), strings.ToLower(desc)) {
			return true
		}
	}
	return false
}

func TestListDefaultAndOrder(t *testing.T) { // TC-LST-001, 060..062, 073, 074
	h := corpus(t)
	rs := h.rows()
	if len(rs) != 96 {
		t.Fatalf("rows: %d", len(rs))
	}
	// rank order: all overdue first, then dated, then no-due
	phase := 0
	prevDue := ""
	for i, r := range rs {
		p := 1
		if r.Status == "overdue" {
			p = 0
		} else if r.due() == "" {
			p = 2
		}
		if p < phase {
			t.Fatalf("row %d (%s) breaks the rank order", i, r.Description)
		}
		if p != phase {
			phase, prevDue = p, ""
		}
		if p < 2 && r.due() < prevDue {
			t.Fatalf("row %d: due dates must ascend within a rank", i)
		}
		prevDue = r.due()
	}
	if !(rs[0].Description == "share first wireframes" && rs[1].Description == "open the repo access request" && rs[0].due() == "2026-09-03" && rs[1].due() == "2026-09-03") {
		t.Errorf("first rows: %q %q", rs[0].Description, rs[1].Description) // TC-LST-061
	}
	if rs[len(rs)-1].due() != "" {
		t.Error("items without a due date come last")
	}
	// table form
	c, out, _ := h.run("list", "--wide")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if c != 0 || len(lines) != 97 || !strings.HasPrefix(lines[0], "ID  Status") {
		t.Errorf("table: %d lines", len(lines))
	}
	for _, l := range lines {
		if strings.Contains(l, "Priya N") && strings.Contains(l, "send the revised quote") {
			if !strings.Contains(l, "2026-09-15 2026-09-15-quote-portal-weekly.md") { // TC-LST-073
				t.Errorf("source must be the latest occurrence: %q", l)
			}
		}
		if strings.Contains(l, "architecture overview") && !strings.HasSuffix(l, "owner?") && !strings.Contains(l, "owner?") {
			t.Errorf("ambiguous owner marker: %q", l)
		}
		if strings.Contains(l, "chase Orbit Labs") && !strings.HasSuffix(l, "date~") {
			t.Errorf("inferred date marker: %q", l)
		}
		if strings.Contains(l, "snapshot the production DB") && !strings.HasSuffix(l, "date?") {
			t.Errorf("unresolved date marker: %q", l)
		}
		if strings.Contains(l, "send the slides") && !strings.HasSuffix(l, "owner? date?") {
			t.Errorf("untitled.md item markers: %q", l)
		}
		if strings.Contains(l, "send the slides") && !strings.Contains(l, "unknown untitled.md") {
			t.Errorf("unknown meeting date source: %q", l)
		}
		if strings.Contains(l, "propose the on-call rotation") && !strings.HasSuffix(l, "date~") {
			t.Errorf("approximate date marker: %q", l)
		}
		if strings.Contains(l, "rotate the staging credentials") && strings.Contains(l, "owner") {
			t.Errorf("roster-inferred owner shows no marker: %q", l)
		}
	}
}

func TestListOwnerOnCorpus(t *testing.T) { // TC-LST-010..018, 020; AC-61
	h := corpus(t)
	rs := h.rows("--owner", "RAHUL mehta")
	if !has(rs, "Anita Desai & Rahul Mehta", "agree on the component API") || !has(rs, "Rahul Mehta", "fix the pagination bug") {
		t.Error("Rahul Mehta incl. co-owned")
	}
	for _, r := range rs {
		if r.Owner.Kind == "ambiguous" {
			t.Errorf("ambiguous item leaked into a full-name query: %s", r.Description)
		}
	}
	rs = h.rows("--owner", "Priya")
	amb := 0
	names := map[string]bool{}
	for _, r := range rs {
		if r.Owner.Kind == "ambiguous" {
			amb++
		}
		for _, n := range r.Owner.Names {
			names[n] = true
		}
	}
	if amb != 4 || !names["Priya Nair"] || !names["Priya Shah"] {
		t.Errorf("--owner Priya: ambiguous=%d names=%v", amb, names)
	}
	rs = h.rows("--owner", "Priya Shah")
	for _, r := range rs {
		if r.Owner.Kind != "person" || r.Owner.Names[0] != "Priya Shah" {
			t.Errorf("Priya Shah query returned %s / %s", r.ownerText(), r.Description)
		}
	}
	if rs = h.rows("--owner", "Priya N."); has(rs, "Priya Shah", "") || len(rs) == 0 {
		t.Error("initial form")
	}
	rs = h.rows("--owner", "Rahul")
	amb = 0
	for _, r := range rs {
		if r.Owner.Kind == "ambiguous" {
			amb++
		}
	}
	if amb != 3 {
		t.Errorf("--owner Rahul ambiguous items: %d", amb)
	}
	if rs = h.rows("--owner", "Priya Nair"); has(rs, "Lena Fischer", "collect user feedback") {
		t.Error("collaborators are not matched")
	}
	if rs = h.rows("--owner", "unassigned"); len(rs) != 2 {
		t.Errorf("unassigned: %d", len(rs))
	}
	for _, q := range []string{"group", "everyone", "team"} {
		if rs = h.rows("--owner", q); len(rs) != 3 {
			t.Errorf("%s: %d", q, len(rs))
		}
	}
	c, out, er := h.run("list", "--owner", "Bob")
	if c != 0 || strings.TrimSpace(out) != "No action items match." || !strings.Contains(er, "no action items match owner 'Bob'") {
		t.Errorf("Bob: %d %q %q", c, out, er)
	}
}

func TestListStatusAndDueOnCorpus(t *testing.T) { // TC-LST-030..033, 040, 041, 044, 050; AC-60, AC-62
	h := corpus(t)
	done, over, open := h.rows("--status", "done"), h.rows("--status", "overdue"), h.rows("--status", "open")
	if len(done) != 13 || len(done)+len(over)+len(open) != 96 {
		t.Errorf("done=%d overdue=%d open=%d", len(done), len(over), len(open))
	}
	if !has(over, "Rahul Mehta", "fix the pagination bug") {
		t.Error("AC-60: pagination bug is overdue")
	}
	for _, r := range over {
		if r.due() == "" || r.State == "done" {
			t.Errorf("overdue must have a due date and not be done: %s", r.Description)
		}
	}
	for _, r := range open {
		if r.due() != "" && r.due() < "2026-10-15" {
			t.Errorf("open item past due: %s %s", r.Description, r.due())
		}
	}
	// due-before is strict, excludes no-due, includes done items
	rs := h.rows("--due-before", "2026-09-10")
	for _, r := range rs {
		if r.due() == "" || r.due() >= "2026-09-10" {
			t.Errorf("due-before leak: %s %s", r.Description, r.due())
		}
	}
	if has(rs, "Karan Joshi", "export last quarter invoices") || !has(rs, "Rahul Mehta", "set up the staging environment") {
		t.Error("exact date excluded; earlier done item included")
	}
	rs = h.rows("--owner", "Rahul Mehta", "--status", "overdue", "--due-before", "2026-09-10")
	if len(rs) != 2 || rs[0].Description != "open the repo access request" || rs[1].Description != "finish login screen" {
		t.Errorf("combined filters: %+v", rs)
	}
	for _, args := range [][]string{{"--status", "pending"}, {"--due-before", "2026-13-01"}} { // AC-62
		if c, _, _ := h.run(append([]string{"list"}, args...)...); c != 2 {
			t.Errorf("%v exit %d", args, c)
		}
	}
	if c, out, _ := h.run("list", "--status", "overdue", "--owner", "unassigned"); c != 0 || out != "No action items match.\n" {
		t.Errorf("empty: %d %q", c, out)
	}
}

func TestListJSONOnCorpus(t *testing.T) { // TC-LST-081..083
	h := corpus(t)
	rs := h.rows()
	q := find(t, rs, "Priya Nair", "send the revised quote")
	if len(q.Occurrences) != 3 || q.Occurrences[0].Meeting.Date != "2026-09-01" || q.Occurrences[2].Meeting.Date != "2026-09-15" || !q.Occurrences[2].Checked {
		t.Errorf("occurrences: %+v", q.Occurrences)
	}
	pag := find(t, rs, "Rahul Mehta", "fix the pagination bug")
	h.today = "2026-09-20"
	if r := find(t, h.rows(), "Rahul Mehta", "fix the pagination bug"); r.Status != "open" || r.State != "open" {
		t.Error("status follows Today")
	}
	if pag.Status != "overdue" {
		t.Error("overdue at 2026-10-15")
	}
	h.today = "2026-09-23" // TC-LST-035 boundary
	if r := find(t, h.rows(), "Rahul Mehta", "fix the pagination bug"); r.Status != "open" {
		t.Errorf("due today is open: %s", r.Status)
	}
	h.today = "2026-09-24"
	if r := find(t, h.rows(), "Rahul Mehta", "fix the pagination bug"); r.Status != "overdue" {
		t.Errorf("day after is overdue: %s", r.Status)
	}
}

func TestDoneAndAssignOnCorpus(t *testing.T) { // AC-53, AC-63; TC-DON-015, 038..040; TC-ING-204, 205
	h := corpus(t)
	rs := h.rows()
	verma := find(t, rs, "Rahul Verma", "review the schema mapping doc")
	amb := find(t, rs, "Rahul Mehta / Rahul Verma", "review Anita's PR")
	if c, out, _ := h.run("done", itoa(verma.ID)); c != 0 || !strings.Contains(out, "marked done: review the schema mapping doc") {
		t.Fatalf("done: %d %q", c, out)
	}
	if c, _, _ := h.run("assign", itoa(amb.ID), "Rahul Mehta"); c != 0 {
		t.Fatal("assign failed")
	}
	// re-ingest: overrides stick, no duplicate items, a warning explains the conflict
	c, out, er := h.run("ingest", notesDir)
	if c != 0 || !strings.Contains(out, "Items: 0 new") || !strings.Contains(er, "was marked done manually but") {
		t.Errorf("re-ingest: %d\n%s\n%s", c, out, er)
	}
	rs = h.rows()
	if len(rs) != 96 {
		t.Errorf("no duplicates after re-ingest: %d", len(rs))
	}
	v := find(t, rs, "Rahul Verma", "review the schema mapping doc")
	if v.State != "done" || v.Completion == nil || v.Completion.Source != "cli" || v.Overrides.Done == nil {
		t.Errorf("done must stick: %+v", v)
	}
	a := find(t, rs, "Rahul Mehta", "review Anita's PR")
	if a.Overrides.Owner == nil || contains(a.Flags, "owner_ambiguous") {
		t.Errorf("assignment must stick: %+v", a)
	}
	// effect on list
	if !has(h.rows("--owner", "Rahul Mehta"), "Rahul Mehta", "review Anita's PR") || has(h.rows("--owner", "Rahul Verma"), "Rahul Mehta", "review Anita's PR") {
		t.Error("list --owner must use the assigned owner")
	}
	if !has(h.rows("--owner", "Rahul"), "Rahul Mehta", "review Anita's PR") {
		t.Error("first-name query still finds it")
	}
	if !has(h.rows("--status", "done"), "Rahul Verma", "review the schema mapping doc") {
		t.Error("list --status done includes it")
	}
	// AC-63
	if c, _, _ := h.run("done", "abc"); c != 2 {
		t.Errorf("done abc: %d", c)
	}
	if c, _, _ := h.run("done", "99999"); c != 3 {
		t.Errorf("done 99999: %d", c)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func withDomain(h *harness) *harness {
	h.writeConfig(`{"email":{"domain":"example.com"}}`)
	return h
}

func TestFollowupGoldenOnCorpus(t *testing.T) { // TC-FUP-010, 016, 018, 019, 020, 021; AC-64
	h := withDomain(corpus(t))
	rs := h.rows()
	id := func(desc string) string { return itoa(find(t, rs, "Rahul Mehta", desc).ID) }
	apiID := itoa(find(t, rs, "Anita Desai & Rahul Mehta", "agree on the component API").ID)
	want := "To: rahul.mehta@example.com\n" +
		"Subject: Follow-up: your open action items (4 overdue)\n\n" +
		"Hi Rahul,\n\n" +
		"Here is a summary of your action items from recent meetings.\n\n" +
		"Overdue\n" +
		"  • #" + id("open the repo access request") + " Open the repo access request: due 2026-09-03 (42 days overdue), Team standup, 2026-09-02\n" +
		"  • #" + id("finish login screen") + " Finish login screen: due 2026-09-09 (36 days overdue), Quote portal weekly, 2026-09-08\n" +
		"  • #" + id("fix the pagination bug") + " Fix the pagination bug: due 2026-09-23 (22 days overdue), Quote portal weekly, 2026-09-22\n" +
		"  • #" + apiID + " Agree on the component API (with Anita Desai): due 2026-09-23 (22 days overdue), Design review (brain dump), 2026-09-18\n\n" +
		"Could you reply with a quick status update on each?\n\n" +
		"Thanks\n"
	c, out, er := h.run("followup", "Rahul Mehta")
	if c != 0 || out != want {
		t.Errorf("golden mismatch (exit %d):\n--- got\n%s\n--- want\n%s", c, out, want)
	}
	// tie order: the lower ID (pagination) before the API item (TC-FUP-016)
	if find(t, rs, "Rahul Mehta", "fix the pagination bug").ID > find(t, rs, "Anita Desai & Rahul Mehta", "agree on the component API").ID {
		t.Error("expected the pagination item to have the lower ID")
	}
	if !strings.Contains(er, "warning: 3 item(s) may also belong to Rahul Mehta") {
		t.Errorf("ambiguity warning: %s", er)
	}
	for _, bad := range []string{"rebase the feature branch", "architecture overview", "Anita's PR", "staging environment", "Deploy the beta"} {
		if strings.Contains(strings.ToLower(out), strings.ToLower(bad)) {
			t.Errorf("must not contain %q", bad)
		}
	}
	// include ambiguous (TC-FUP-019)
	_, out, er = h.run("followup", "Rahul Mehta", "--include-ambiguous")
	for _, w := range []string{
		"Please confirm whether these are yours\n",
		"Rebase the feature branch (could also be Rahul Verma): due 2026-09-24 (21 days overdue), Team standup, 2026-09-23",
		"Prepare the architecture overview (could also be Rahul Verma): due 2026-10-02 (13 days overdue), Q4 planning offsite, 2026-09-30",
		"Review Anita's PR (could also be Rahul Verma): due 2026-10-08 (7 days overdue), Team standup, 2026-10-07",
		"(4 overdue)",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("--include-ambiguous lacks %q:\n%s", w, out)
		}
	}
	if strings.Contains(er, "warning") || strings.Index(out, "Rebase") > strings.Index(out, "Prepare the architecture") || strings.Index(out, "Prepare the architecture") > strings.Index(out, "Review Anita") {
		t.Error("ambiguous items are ordered by due date and raise no warning")
	}
	_, js, _ := h.run("followup", "Rahul Mehta", "--include-ambiguous", "--json")
	var p struct {
		ItemIDs  []int    `json:"item_ids"`
		Warnings []string `json:"warnings"`
	}
	json.Unmarshal([]byte(js), &p)
	if len(p.ItemIDs) != 7 || len(p.Warnings) != 0 {
		t.Errorf("payload: %+v", p)
	}
	// mixed open/overdue at an earlier date (TC-FUP-015)
	h.today = "2026-09-20"
	_, out, _ = h.run("followup", "Rahul Mehta")
	if !strings.Contains(out, "(2 overdue)") || !strings.Contains(out, "(17 days overdue)") || !strings.Contains(out, "(11 days overdue)") ||
		!strings.Contains(out, "\nOpen\n") || !strings.Contains(out, "Fix the pagination bug: due 2026-09-23, Quote portal weekly, 2026-09-22") {
		t.Errorf("mixed sections:\n%s", out)
	}
	h.today = "2026-09-01"
	if _, out, _ = h.run("followup", "Rahul Mehta"); !strings.Contains(out, "Subject: Follow-up: your open action items\n") {
		t.Errorf("no parenthesis without overdue items:\n%s", out)
	}
}

func TestFollowupContentOnCorpus(t *testing.T) { // TC-FUP-011..013, 017, 023..029
	h := withDomain(corpus(t))
	_, out, _ := h.run("followup", "Anita Desai")
	if !strings.Contains(out, "Agree on the component API (with Rahul Mehta)") || !strings.Contains(out, "Share updated wireframes: due 2026-09-24 (21 days overdue), Quote portal weekly, 2026-09-22") {
		t.Errorf("Anita:\n%s", out)
	}
	_, out, _ = h.run("followup", "Priya Nair")
	if strings.Contains(out, "Collect user feedback") {
		t.Error("collaborator items are not included")
	}
	_, out, _ = h.run("followup", "Lena Fischer")
	for _, g := range []string{"Review the prototype", "Submit their Q4 goals", "Decide on the launch date", "CRM notes", "design-system changelog"} {
		if strings.Contains(out, g) {
			t.Errorf("group/unassigned item leaked: %s", g)
		}
	}
	_, out, _ = h.run("followup", "Meera Iyer")
	if !strings.Contains(out, "Chase Orbit Labs: due 2026-10-09 (approx.) (6 days overdue), Sales pipeline, 2026-10-03") {
		t.Errorf("approx:\n%s", out)
	}
	_, out, _ = h.run("followup", "Sam Okafor")
	if !strings.Contains(out, "Propose the on-call rotation: due 2026-10-15 (approx.), Q4 planning offsite, 2026-09-30") ||
		!strings.Contains(out, "Share the VPN guide: no due date, Team standup, 2026-09-02") ||
		!strings.Contains(out, "Chase the vendor: no due date, untitled, date unknown") {
		t.Errorf("Sam:\n%s", out)
	}
	if strings.Index(out, "Share the VPN guide") < strings.Index(out, "Propose the on-call rotation") {
		t.Error("no-due items come after dated ones within a section")
	}
	for _, leak := range []string{"pen-test", "ex-contractors", "shared outside this group", "Discussion"} { // TC-FUP-028
		if strings.Contains(out, leak) {
			t.Errorf("note prose leaked into the email: %q", leak)
		}
	}
	for _, args := range [][]string{{"followup", "Priya"}, {"followup", "Rahul"}} {
		if c, o, _ := h.run(args...); c != 4 || o != "" {
			t.Errorf("%v: %d", args, c)
		}
	}
	if c, _, _ := h.run("followup", "Bob"); c != 3 {
		t.Error("unknown person")
	}
}

func TestFollowupAfterAssignOnCorpus(t *testing.T) { // TC-FUP-062, TC-DON-040
	h := withDomain(corpus(t))
	rs := h.rows()
	amb := find(t, rs, "Rahul Mehta / Rahul Verma", "review Anita's PR")
	if c, _, _ := h.run("assign", itoa(amb.ID), "Rahul Mehta"); c != 0 {
		t.Fatal("assign")
	}
	c, out, er := h.run("followup", "Rahul Mehta")
	if c != 0 || !strings.Contains(out, "Review Anita's PR: due 2026-10-08") || !strings.Contains(er, "2 item(s) may also belong") {
		t.Errorf("%d\n%s\n%s", c, out, er)
	}
}

func TestEndToEndCommandMatrix(t *testing.T) { // the user's checklist, end to end on a fresh store
	h := withDomain(newHarness(t))
	steps := []struct {
		args []string
		want int
	}{
		{[]string{"ingest", notesDir}, 0},
		{[]string{"list"}, 0},
		{[]string{"list", "--owner", "Priya"}, 0},
		{[]string{"list", "--status", "open"}, 0},
		{[]string{"list", "--status", "done"}, 0},
		{[]string{"list", "--status", "overdue"}, 0},
		{[]string{"list", "--due-before", "2026-12-10"}, 0},
		{[]string{"done", "101"}, 3}, // the store only holds 96 items
		{[]string{"done", "5"}, 0},
		{[]string{"followup"}, 2}, // the owner argument is required
		{[]string{"followup", "Rahul Mehta"}, 0},
		{[]string{"help"}, 0},
	}
	for _, s := range steps {
		if c, _, er := h.run(s.args...); c != s.want {
			t.Errorf("%v: exit %d, want %d (%s)", s.args, c, s.want, er)
		}
	}
	h.today = "2026-12-01"
	dated := 0
	for _, r := range h.rows() {
		if r.due() != "" {
			dated++
		}
	}
	if got := len(h.rows("--due-before", "2026-12-10")); got != dated || dated == 0 {
		t.Errorf("--due-before 2026-12-10 returned %d rows; expected all %d items that have a due date", got, dated)
	}
}

func TestDeterminismAcrossFullRun(t *testing.T) { // TC-CORE-68
	a, b := withDomain(corpus(t)), withDomain(corpus(t))
	for _, args := range [][]string{{"list"}, {"list", "--json"}, {"list", "--status", "overdue"}, {"followup", "Rahul Mehta", "--json"}} {
		_, x, ex := a.run(args...)
		_, y, ey := b.run(args...)
		if x != y || ex != ey {
			t.Errorf("%v differs between identical runs", args)
		}
	}
	ba, _ := os.ReadFile(a.store)
	bb, _ := os.ReadFile(b.store)
	if string(ba) != string(bb) {
		t.Error("stores must be byte-identical")
	}
}
