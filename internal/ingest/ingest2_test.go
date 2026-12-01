package ingest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/model"
	"actiontrack/internal/core/store"
)

func TestOwnerResolutionOnCorpus(t *testing.T) { // TC-ING-140..150
	d := ingestCorpus(t).d
	// attendees disambiguate (AC-30)
	findItem(t, d, "Priya Shah", "draft the test plan for invoice rounding")
	findItem(t, d, "Rahul Verma", "review the schema mapping doc")
	findItem(t, d, "Priya Nair", "send the revised quote to Acme")
	findItem(t, d, "Rahul Mehta", "set up the staging environment")
	// initials (AC-31)
	findItem(t, d, "Priya Shah", "run the invoice rounding tests")
	findItem(t, d, "Priya Nair", "notify customers about the maintenance window")
	// the seven ambiguous lines (AC-32)
	amb := map[string]string{
		"sign off the cutover checklist": "Priya Nair / Priya Shah", "own the hiring plan for the two QA roles": "Priya Nair / Priya Shah",
		"circulate the go/no-go summary": "Priya Nair / Priya Shah", "send the slides": "Priya Nair / Priya Shah",
		"rebase the feature branch": "Rahul Mehta / Rahul Verma", "prepare the architecture overview": "Rahul Mehta / Rahul Verma",
		"review Anita's PR": "Rahul Mehta / Rahul Verma",
	}
	for desc, who := range amb {
		it := findItem(t, d, who, desc)
		if it.Owner.Kind != model.OwnerKindAmbiguous || !it.Flags.Has(model.FlagOwnerAmbiguous) {
			t.Errorf("%s: %+v", desc, it.Owner)
		}
	}
	// roster fallback (AC-13)
	it := findItem(t, d, "Sam Okafor", "rotate the staging credentials")
	if !it.Flags.Has(model.FlagOwnerInferredFromRoster) {
		t.Errorf("roster flag: %v", it.Flags)
	}
	if it := findItem(t, d, "Sam Okafor", "enable MFA on all admin accounts"); it.Flags.Has(model.FlagOwnerInferredFromRoster) {
		t.Error("attendee-resolved owners carry no roster flag")
	}
	// handle, co-owner, collaborator (AC-33)
	findItem(t, d, "Anita Desai", "audit colour contrast on the dashboard")
	findItem(t, d, "Anita Desai & Rahul Mehta", "agree on the component API")
	lena := findItem(t, d, "Lena Fischer", "collect user feedback on the prototype")
	if !reflect.DeepEqual(lena.Collaborators, []string{"Priya Nair"}) {
		t.Errorf("collaborators: %v", lena.Collaborators)
	}
	// unassigned and group (AC-34)
	for _, p := range [][2]string{{"(unassigned)", "update the CRM notes"}, {"(unassigned)", "write the design-system changelog"},
		{"Everyone", "review the prototype before the next review"}, {"Everyone", "submit their Q4 goals"}, {"Team", "decide on the launch date"}} {
		if p[1] == "review the prototype before the next review" {
			p[1] = "review the prototype"
		}
		findItem(t, d, p[0], p[1])
	}
}

func TestOwnerEdgeCasesSynthetic(t *testing.T) { // TC-ING-144, 148, 151, 152
	e := newEnv(t)
	dir := mkDir(t, map[string]string{
		"2026-09-01-a.md": note("2026-09-01", "Anita Desai, Sam Okafor", "- [ ] Alex to book the room", "- [ ] Sam to review"),
		"2026-09-02-b.md": note("2026-09-02", "Anita Desai", "- [ ] Sam to review the plan"),
		"2026-09-03-c.md": note("2026-09-03", "Priya Nair, Priya Shah, Lena Fischer", "- [ ] Lena (with Priya) to x", "- [ ] Anita & Priya to y"),
	})
	if c, _, er := e.run("ingest", dir); c != 0 {
		t.Fatal(er)
	}
	d := e.data()
	alex := findItem(t, d, "Alex", "book the room")
	if alex.Owner.Kind != model.OwnerKindUnknown || !alex.Flags.Has(model.FlagOwnerUnknown) {
		t.Errorf("unknown owner: %+v %v", alex.Owner, alex.Flags)
	}
	sam := findItem(t, d, "Sam Okafor", "review the plan")
	if !sam.Flags.Has(model.FlagOwnerInferredFromRoster) {
		t.Error("name not among attendees falls back to the roster")
	}
	lena := findItem(t, d, "Lena Fischer", "x")
	if len(lena.Collaborators) != 0 {
		t.Errorf("ambiguous collaborator must not be stored: %v", lena.Collaborators)
	}
	co := findItem(t, d, "Anita Desai / Priya Nair / Priya Shah", "y")
	if co.Owner.Kind != model.OwnerKindAmbiguous || !co.Flags.Has(model.FlagOwnerAmbiguous) {
		t.Errorf("interim co-owner rule: %+v", co.Owner)
	}
	_, out, _ := e.run("ingest", dir, "--json")
	if !strings.Contains(out, "collaborator 'Priya' not resolved") || !strings.Contains(out, "co-owner list is partly unresolved") {
		t.Errorf("warnings missing in report:\n%s", out)
	}
}

func TestMergeSemanticsSynthetic(t *testing.T) { // TC-ING-181..189
	e := newEnv(t)
	dir := mkDir(t, map[string]string{
		"2026-09-01-a.md": note("2026-09-01", "Priya Nair, Priya Shah, Sam Okafor", "- [ ] Priya N. to send the revised quote — by Friday", "- [x] Priya S. to send slides", "- [ ] Priya N. to send slides", "- [ ] Sam to dup", "- [ ] Sam to dup"),
		"2026-09-08-b.md": note("2026-09-08", "Priya Nair, Priya Shah", "- [ ] Priya N. to send revised quote.", "- [ ] Priya N. to SEND  A revised QUOTE", "- [ ] Priya N. to reopen me", "- [ ] Priya N. to keep the date by Monday", "- [ ] Priya N. to snapshot before cutover"),
		"2026-09-15-c.md": note("2026-09-15", "Priya Nair, Priya Shah", "- [ ] Priya N. to reopen me", "- [x] Priya N. to keep the date", "- [ ] Priya N. to snapshot before cutover"),
		"2026-09-20-d.md": note("2026-09-20", "Priya Nair", "- [x] Priya to reopen me"),
		"2026-09-20-e.md": note("2026-09-20", "Priya Nair", "- [ ] Priya to reopen me"),
		"undated.md":      "- [ ] Priya Nair to reopen me\n",
	})
	if c, _, er := e.run("ingest", dir); c != 0 {
		t.Fatal(er)
	}
	d := e.data()
	if it := findItem(t, d, "Priya Nair", "send revised quote"); len(it.Occurrences) != 3 {
		t.Errorf("normalised duplicates should merge: %d", len(it.Occurrences))
	}
	if a, b := findItem(t, d, "Priya Nair", "send slides"), findItem(t, d, "Priya Shah", "send slides"); a.ID == b.ID {
		t.Error("same text with different owners must stay separate")
	}
	if it := findItem(t, d, "Sam Okafor", "dup"); len(it.Occurrences) != 2 {
		t.Errorf("duplicate in one file: %d", len(it.Occurrences))
	}
	// 09-08 "[ ]" then 09-15 "[ ]" then 09-20 d "[x]" then 09-20 e "[ ]": e.md sorts after d.md -> open; undated sorts first
	it := findItem(t, d, "Priya Nair", "reopen me")
	if it.State != model.StateOpen || len(it.Occurrences) != 5 || it.Occurrences[0].Meeting.Date != "" {
		t.Errorf("latest unchecked reopens / unknown date first: state=%s n=%d first=%q", it.State, len(it.Occurrences), it.Occurrences[0].Meeting.Date)
	}
	it = findItem(t, d, "Priya Nair", "keep the date")
	if it.State != model.StateDone || it.Due.Date != "2026-09-14" {
		t.Errorf("missing due does not erase an earlier one: %+v %v", it.Due, it.State)
	}
	it = findItem(t, d, "Priya Nair", "snapshot")
	if it.Due.Date != "" || !it.Due.Flags.Has(model.FlagDateUnresolved) || it.Due.RawText != "before cutover" {
		t.Errorf("unresolved due keeps raw text: %+v", it.Due)
	}
	if it := findItem(t, d, "Priya Nair", "send revised quote"); it.Description != "send revised quote" {
		// governing occurrence is 09-08 file b, line "SEND  A revised QUOTE" -> description comes from the latest occurrence
		if !strings.EqualFold(strings.Join(strings.Fields(strings.ReplaceAll(it.Description, "A ", "")), " "), "send revised quote") {
			t.Errorf("description from latest occurrence: %q", it.Description)
		}
	}
}

func TestUnknownDateNeverOverridesDated(t *testing.T) { // TC-ING-185
	e := newEnv(t)
	dir := mkDir(t, map[string]string{
		"2026-09-01-a.md": note("2026-09-01", "Sam Okafor", "- [x] Sam to finish it"),
		"zz-undated.md":   "- [ ] Sam Okafor to finish it\n",
	})
	e.run("ingest", dir)
	if it := findItem(t, e.data(), "Sam Okafor", "finish it"); it.State != model.StateDone {
		t.Errorf("an undated unchecked occurrence must not reopen: %s", it.State)
	}
	// same-date tie: later file name is later (TC-ING-186)
	dir = mkDir(t, map[string]string{
		"2026-09-01-a.md": note("2026-09-01", "Sam Okafor", "- [ ] Sam to tie"),
		"2026-09-01-b.md": note("2026-09-01", "Sam Okafor", "- [x] Sam to tie"),
	})
	e2 := newEnv(t)
	e2.run("ingest", dir)
	if it := findItem(t, e2.data(), "Sam Okafor", "tie"); it.State != model.StateDone {
		t.Errorf("tie broken by file name: %s", it.State)
	}
}

func TestIdempotentAndStableIDs(t *testing.T) { // TC-ING-195, 196, 210, 191; AC-05
	e := newEnv(t)
	e.run("ingest", notesDir)
	first, _ := os.ReadFile(e.store)
	_, out, _ := e.run("ingest", notesDir)
	second, _ := os.ReadFile(e.store)
	if string(first) != string(second) {
		t.Error("second run must leave the store byte-identical")
	}
	if !strings.Contains(out, "Items: 0 new, 0 updated, 96 unchanged") {
		t.Errorf("report:\n%s", out)
	}
	if _, err := os.Stat(e.store + ".bak"); err == nil {
		t.Error("no backup should be taken when nothing changed")
	}
	d := e.data()
	for i, it := range d.Items { // IDs 1..96 in (meeting date, file, line) order, no gaps
		if it.ID != i+1 {
			t.Fatalf("IDs not dense: %d at %d", it.ID, i)
		}
	}
	// the same corpus into a fresh store gives the same IDs (TC-ING-191)
	e2 := newEnv(t)
	e2.run("ingest", notesDir)
	b1, _ := os.ReadFile(e.store)
	b2, _ := os.ReadFile(e2.store)
	if string(b1) != string(b2) {
		t.Error("fresh stores must be identical (determinism, TC-ING-228)")
	}
}

func copyNotes(t *testing.T) string {
	dir := t.TempDir()
	ents, _ := os.ReadDir(notesDir)
	for _, en := range ents {
		b, _ := os.ReadFile(filepath.Join(notesDir, en.Name()))
		os.WriteFile(filepath.Join(dir, en.Name()), b, 0o644)
	}
	return dir
}

func edit(t *testing.T, dir, name, from, to string) {
	p := filepath.Join(dir, name)
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), from) {
		t.Fatalf("%s lacks %q", name, from)
	}
	os.WriteFile(p, []byte(strings.Replace(string(b), from, to, 1)), 0o644)
}

func TestReingestChangesAndOrphans(t *testing.T) { // TC-ING-197..203
	e := newEnv(t)
	dir := copyNotes(t)
	e.run("ingest", dir)
	before := e.data()
	id := findItem(t, before, "Lena Fischer", "pull Acme's usage report for the last 6 months").ID

	// changed due date -> same ID, updated
	edit(t, dir, "2026-09-10-acme-renewal-prep.md", "last 6 months by tomorrow", "last 6 months by Monday")
	_, out, _ := e.run("ingest", dir)
	if !strings.Contains(out, "Items: 0 new, 1 updated, 95 unchanged") {
		t.Errorf("TC-197 report:\n%s", out)
	}
	it := e.data().Item(id)
	if it.Due.Date != "2026-09-14" || it.Orphaned {
		t.Errorf("due: %+v", it.Due)
	}

	// reworded unique line -> old orphaned, new created
	edit(t, dir, "2026-09-10-acme-renewal-prep.md", "pull Acme's usage report", "fetch Acme's usage report")
	_, out, _ = e.run("ingest", dir)
	d := e.data()
	if !d.Item(id).Orphaned || !strings.Contains(out, fmt.Sprintf("#%d", id)) || !strings.Contains(out, "Orphaned") {
		t.Errorf("TC-199: orphan not reported:\n%s", out)
	}
	if len(d.Items) != 97 {
		t.Errorf("a new item should exist: %d", len(d.Items))
	}
	// revival
	edit(t, dir, "2026-09-10-acme-renewal-prep.md", "fetch Acme's usage report", "pull Acme's usage report")
	e.run("ingest", dir)
	d = e.data()
	if d.Item(id).Orphaned {
		t.Error("TC-201: orphan must revive when the text returns")
	}

	// removing one of two copies keeps the item active (TC-200)
	qid := findItem(t, d, "Priya Nair", "send the revised quote to Acme").ID
	edit(t, dir, "2026-09-08-quote-portal-weekly.md", "- [ ] Priya N. to send revised quote to Acme — by Friday\n", "")
	e.run("ingest", dir)
	if q := e.data().Item(qid); q.Orphaned || len(q.Occurrences) != 2 {
		t.Errorf("TC-200: %+v", q.Orphaned)
	}

	// deleting a file from the folder leaves its items unchanged (TC-202)
	nBefore := len(e.data().Items)
	os.Remove(filepath.Join(dir, "2026-10-14-acme-renewal-wrapup.md"))
	_, out, _ = e.run("ingest", dir)
	if len(e.data().Items) != nBefore || strings.Contains(out, "Orphaned") {
		t.Errorf("TC-202:\n%s", out)
	}

	// previously ingested file now empty (TC-203)
	os.WriteFile(filepath.Join(dir, "2026-09-02-standup.md"), nil, 0o644)
	c, out, er := e.run("ingest", dir)
	if c != 0 || !strings.Contains(out, "empty file") || !strings.Contains(er, "previously ingested; stored items retained") {
		t.Errorf("TC-203: %d\n%s\n%s", c, out, er)
	}
	if it := findItem(t, e.data(), "Sam Okafor", "share the VPN guide"); it.Orphaned {
		t.Error("items of a now-empty file are retained")
	}
}

func TestStickyOverridesOnReingest(t *testing.T) { // TC-ING-204, 205
	e := newEnv(t)
	e.run("ingest", notesDir)
	d := e.data()
	doneItem := findItem(t, d, "Rahul Verma", "review the schema mapping doc")
	ambItem := findItem(t, d, "Rahul Mehta / Rahul Verma", "review Anita's PR")
	// simulate what the done module records
	d.Item(doneItem.ID).Overrides.Done = &model.DoneOverride{Date: "2026-10-15"}
	d.Item(doneItem.ID).State = model.StateDone
	d.Item(ambItem.ID).Overrides.Owner = &model.OwnerOverride{Name: "Rahul Mehta", Date: "2026-10-15"}
	saveData(t, e, d)
	c, out, er := e.run("ingest", notesDir)
	if c != 0 {
		t.Fatal(er)
	}
	d = e.data()
	got := d.Item(doneItem.ID)
	if got.State != model.StateDone || got.Completion == nil || got.Completion.Source != "cli" {
		t.Errorf("manual done must stick: %+v", got.Completion)
	}
	if !strings.Contains(er, fmt.Sprintf("item #%d was marked done manually but", doneItem.ID)) {
		t.Errorf("warning missing:\n%s", er)
	}
	a := d.Item(ambItem.ID)
	if a.Owner.Display() != "Rahul Mehta" || a.Flags.Has(model.FlagOwnerAmbiguous) || len(d.Items) != 96 || !strings.Contains(out, "0 new") {
		t.Errorf("manual owner must stick without creating a duplicate: %+v items=%d", a.Owner, len(d.Items))
	}
}

func TestRosterChangeRekeysItems(t *testing.T) { // TC-ING-153, 190, 206 (documents CL-18)
	e := newEnv(t)
	dir := t.TempDir()
	copyOne := func(n string) {
		b, _ := os.ReadFile(filepath.Join(notesDir, n))
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	copyOne("2026-09-23-standup.md")
	e.run("ingest", dir)
	d := e.data()
	if it := findItem(t, d, "Sam", "rotate the staging credentials"); it.Owner.Kind != model.OwnerKindUnknown {
		t.Errorf("empty roster: Sam is unknown, got %v", it.Owner.Kind)
	}
	ents, _ := os.ReadDir(notesDir)
	for _, en := range ents {
		if strings.HasSuffix(en.Name(), ".md") {
			copyOne(en.Name())
		}
	}
	e.run("ingest", dir)
	d = e.data()
	findItem(t, d, "Sam Okafor", "rotate the staging credentials")
	orph := 0
	for _, it := range d.Items {
		if it.Orphaned {
			orph++
		}
	}
	if orph != 2 { // the two roster-less items of the first run: Sam (now resolved) and Rahul (now ambiguous)
		t.Errorf("orphaned from the first run: %d", orph)
	}
	// the active items equal an all-at-once run, by key (TC-ING-153/190)
	e2 := newEnv(t)
	e2.run("ingest", dir)
	keys := func(d *model.Data) []string {
		var ks []string
		for _, it := range d.Items {
			if !it.Orphaned {
				ks = append(ks, fmt.Sprintf("%s|%s|%s|%s", it.Key, it.State, it.Due.Date, it.Owner.Display()))
			}
		}
		sort.Strings(ks)
		return ks
	}
	if !reflect.DeepEqual(keys(d), keys(e2.data())) {
		t.Error("final active items must not depend on batching")
	}
}

func TestPersistenceFailureAndLock(t *testing.T) { // TC-ING-207, 209
	if os.Getuid() == 0 {
		t.Skip("permissions not enforced for root")
	}
	e := newEnv(t)
	e.run("ingest", notesDir)
	before, _ := os.ReadFile(e.store)
	dir := copyNotes(t)
	edit(t, dir, "2026-09-10-acme-renewal-prep.md", "last 6 months by tomorrow", "last 6 months by Monday")
	sd := filepath.Dir(e.store)
	os.Chmod(sd, 0o555)
	c, out, er := e.run("ingest", dir)
	os.Chmod(sd, 0o755)
	after, _ := os.ReadFile(e.store)
	if c == 0 {
		t.Fatalf("expected a failure; out:\n%s", out)
	}
	if string(before) != string(after) || strings.Contains(out, "Files:") {
		t.Errorf("store must be unchanged and no success report printed (exit %d): %s", c, er)
	}
	entries, _ := os.ReadDir(sd)
	for _, en := range entries {
		if strings.HasSuffix(en.Name(), ".tmp") {
			t.Errorf("temp file left: %s", en.Name())
		}
	}
}

func TestReportJSONAndStreams(t *testing.T) { // TC-ING-216..222
	e := newEnv(t)
	c, out, er := e.run("ingest", notesDir)
	if c != 0 {
		t.Fatal(er)
	}
	if strings.Contains(out, "warning:") || !strings.Contains(er, "warning: untitled.md: no meeting date found") {
		t.Errorf("warnings belong on stderr only:\nout=%s\nerr=%s", out, er)
	}
	if strings.Contains(er, "trace:") {
		t.Error("no trace without --verbose")
	}
	idx := func(s string) int { return strings.Index(out, s) }
	if !(idx("2026-09-01-quote") < idx("2026-09-02-standup") && idx("2026-10-14") < idx("scratch.md") && idx("scratch.md") < idx("untitled.md")) {
		t.Error("files must be reported in name order")
	}
	e2 := newEnv(t)
	c, out, er = e2.run("ingest", notesDir, "--json")
	var rep Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil || c != 0 {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(rep.Files) != 35 || rep.Summary.ItemsNew != 96 || rep.Summary.FilesSkipped != 2 || rep.Summary.Flagged.AmbiguousOwner != 7 || rep.Orphaned == nil {
		t.Errorf("%+v", rep.Summary)
	}
	if strings.Contains(er, "warning:") {
		t.Error("--json mode keeps warnings in the document")
	}
	var raw map[string]any
	json.Unmarshal([]byte(out), &raw)
	for _, k := range []string{"files", "summary", "orphaned", "warnings"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("missing key %s", k)
		}
	}
}

func TestVerboseTrace(t *testing.T) { // TC-ING-221
	e := newEnv(t)
	_, _, er := e.run("ingest", notesDir, "--verbose")
	for _, want := range []string{
		"trace: 2026-09-21-incident-review.md:", "excluded (blockquote)", "action item (task)",
		"due: 'by Friday' -> 2026-09-04 (DR-06)", "owner: 'Rahul' -> ambiguous {Rahul Mehta, Rahul Verma}",
		"excluded (comment)", "excluded (code block)", "excluded (front matter)", "action item (table_row)", "action item (action_line)",
	} {
		if !strings.Contains(er, want) {
			t.Errorf("trace missing %q", want)
		}
	}
}

func TestFuzzAndDeterminism(t *testing.T) { // TC-ING-227, 228
	e := newEnv(t)
	dir := t.TempDir()
	ents, _ := os.ReadDir(notesDir)
	n := 0
	for _, en := range ents {
		b, _ := os.ReadFile(filepath.Join(notesDir, en.Name()))
		if len(b) == 0 {
			continue
		}
		for k := 1; k <= 8; k++ {
			cut := len(b) * k / 9
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d-%s", k, strings.TrimSuffix(en.Name(), ".txt")+".md")), b[:cut], 0o644)
			n++
		}
	}
	noise := make([]byte, 4096)
	for i := range noise {
		noise[i] = byte(i*131 + 7)
	}
	os.WriteFile(filepath.Join(dir, "noise.md"), noise, 0o644)
	c, out, er := e.run("ingest", dir)
	if c != 0 || strings.Contains(er, "internal error") || strings.Contains(out, "internal error") {
		t.Fatalf("fuzz: exit %d\n%s\n%s", c, er, out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, ".md") && !strings.Contains(l, "ingested") && !strings.Contains(l, "skipped") && !strings.HasPrefix(l, "    !") {
			t.Errorf("every file must be ingested or skipped: %q", l)
		}
	}
}

func TestPerformance1000Notes(t *testing.T) { // TC-ING-225 / NFR-03
	if testing.Short() || raceEnabled {
		t.Skip("timing test: skipped in short mode and under -race")
	}
	e := newEnv(t)
	dir := t.TempDir()
	src, _ := os.ReadFile(filepath.Join(notesDir, "2026-09-30-q4-offsite.md"))
	filler := strings.Repeat("Discussion text that makes the note long. ", 2000)
	for i := 0; i < 1000; i++ {
		body := strings.Replace(string(src), "Date: 2026-09-30", fmt.Sprintf("Date: 2026-%02d-%02d", 1+i%12, 1+i%28), 1)
		body = strings.Replace(body, "Nothing agreed.", filler, 1)
		body += fmt.Sprintf("\n- [ ] Sam to unique task number %d by Friday\n", i)
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("2026-01-01-note-%04d.md", i)), []byte(body), 0o644)
	}
	start := time.Now()
	c, _, er := e.run("ingest", dir)
	el := time.Since(start)
	if c != 0 {
		t.Fatal(er)
	}
	if el > 5*time.Second {
		t.Errorf("1000 notes took %v (limit 5s)", el)
	}
	t.Logf("1000 notes ingested in %v", el)
}

func saveData(t *testing.T, e *env, d *model.Data) {
	t.Helper()
	if _, err := store.Save(e.store, d); err != nil {
		t.Fatal(err)
	}
}
