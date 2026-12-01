package ingest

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

type env struct {
	t     *testing.T
	store string
	cfg   string
	today string
}

func newEnv(t *testing.T) *env {
	d := t.TempDir()
	return &env{t: t, store: filepath.Join(d, "state", "store.json"), today: "2026-10-15"}
}

func (e *env) run(args ...string) (code int, out, errOut string) {
	e.t.Helper()
	root := cli.NewRoot("actiontrack", "test")
	root.Register(Command())
	var o, er bytes.Buffer
	full := append([]string{"--store", e.store, "--today", e.today}, args...)
	if e.cfg != "" {
		full = append([]string{"--config", e.cfg}, full...)
	}
	code = root.Execute(full, cli.Options{Stdout: &o, Stderr: &er, Getenv: func(string) string { return "" },
		Now: func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) }})
	return code, o.String(), er.String()
}

func (e *env) data() *model.Data {
	e.t.Helper()
	d, err := store.Load(e.store)
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

// item finds an active item by owner display text and description.
func findItem(t *testing.T, d *model.Data, owner, desc string) *model.Item {
	t.Helper()
	for i := range d.Items {
		it := &d.Items[i]
		if it.Orphaned {
			continue
		}
		if it.Owner.Display() == owner && normalizeDescription(it.Description) == normalizeDescription(desc) {
			return it
		}
	}
	t.Fatalf("no item %q / %q", owner, desc)
	return nil
}

func mkDir(t *testing.T, files map[string]string) string {
	d := t.TempDir()
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(d, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func note(date, attendees string, lines ...string) string {
	s := "# Meeting: T\nDate: " + date + "\n"
	if attendees != "" {
		s += "Attendees: " + attendees + "\n"
	}
	return s + "\n## Action items\n" + strings.Join(lines, "\n") + "\n"
}

func TestFolderValidation(t *testing.T) { // TC-ING-001..006
	e := newEnv(t)
	if c, _, er := e.run("ingest", "/no/such/folder"); c != 2 || !strings.Contains(er, "/no/such/folder") {
		t.Errorf("missing: %d %s", c, er)
	}
	f := filepath.Join(t.TempDir(), "a.md")
	os.WriteFile(f, []byte("x"), 0o644)
	if c, _, er := e.run("ingest", f); c != 2 || !strings.Contains(er, "not a directory") {
		t.Errorf("file: %d %s", c, er)
	}
	if os.Getuid() != 0 {
		dir := t.TempDir()
		sub := filepath.Join(dir, "locked")
		os.Mkdir(sub, 0o000)
		defer os.Chmod(sub, 0o755)
		if c, _, er := e.run("ingest", sub); c != 2 || !strings.Contains(er, "permission denied") {
			t.Errorf("unreadable: %d %s", c, er)
		}
	}
	empty := t.TempDir()
	if c, out, _ := e.run("ingest", empty); c != 0 || !strings.Contains(out, "0 files scanned") || store.Exists(e.store) {
		t.Errorf("empty folder: %d %q", c, out)
	}
	only := mkDir(t, map[string]string{"a.txt": "- [ ] Sam to x"})
	if c, out, _ := e.run("ingest", only); c != 0 || !strings.Contains(out, "0 files scanned") || store.Exists(e.store) {
		t.Errorf("only txt: %d %q", c, out)
	}
	for _, args := range [][]string{{"ingest"}, {"ingest", "a", "b"}, {"ingest", "--bogus", "x"}} {
		if c, _, er := e.run(args...); c != 2 || !strings.Contains(er, "Usage:") {
			t.Errorf("%v: %d %s", args, c, er)
		}
	}
}

func TestDiscovery(t *testing.T) { // TC-ING-007..012
	e := newEnv(t)
	dir := mkDir(t, map[string]string{
		"b.md": note("2026-09-01", "Sam Okafor", "- [ ] Sam to b"), "a.MD": note("2026-09-01", "Sam Okafor", "- [ ] Sam to a"),
		"c.txt": "- [ ] Sam to book the venue",
	})
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "inner.md"), []byte(note("2026-09-01", "", "- [ ] Sam to inner")), 0o644)
	os.Mkdir(filepath.Join(dir, "dir.md"), 0o755)
	os.Symlink(filepath.Join(dir, "b.md"), filepath.Join(dir, "link.md"))
	os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "dangling.md"))
	c, out, er := e.run("ingest", dir, "--verbose")
	if c != 0 {
		t.Fatal(er)
	}
	order := []string{"a.MD", "b.md", "dangling.md", "link.md"}
	last := -1
	for _, n := range order {
		i := strings.Index(out, n)
		if i < 0 || i < last {
			t.Errorf("order/presence of %s in:\n%s", n, out)
		}
		last = i
	}
	if !strings.Contains(out, "dangling.md") || !strings.Contains(out, "unreadable:") {
		t.Errorf("dangling symlink must be skipped as unreadable:\n%s", out)
	}
	for _, want := range []string{"c.txt", "not a .md file", "dir.md", "not a regular file"} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose output missing %q", want)
		}
	}
	if strings.Contains(out, "inner.md") {
		t.Error("subfolders must not be scanned")
	}
	d := e.data()
	for _, it := range d.Items {
		if strings.Contains(it.Description, "venue") || strings.Contains(it.Description, "inner") {
			t.Errorf("leaked item %q", it.Description)
		}
	}
	if !strings.Contains(out, "3 scanned") && !strings.Contains(out, "4 scanned") {
		t.Errorf("summary:\n%s", out)
	}
}

func TestFileGate(t *testing.T) { // TC-ING-013..019
	e := newEnv(t)
	e.cfg = filepath.Join(t.TempDir(), "c.json")
	os.WriteFile(e.cfg, []byte(`{"ingest":{"max_file_bytes":1000}}`), 0o644)
	ok := note("2026-09-01", "Sam Okafor", "- [ ] Sam to fine")
	files := map[string]string{
		"1-ok.md": ok, "2-empty.md": "", "3-space.md": "\n  \n\t", "4-nul.md": "# Meeting\x00 X",
		"5-bad.md": "# Meeting\n- [ ] A to b \xff\xfe", "6-big.md": ok + strings.Repeat("x", 2000),
	}
	dir := mkDir(t, files)
	if os.Getuid() != 0 {
		os.WriteFile(filepath.Join(dir, "7-noperm.md"), []byte(ok), 0o000)
	}
	c, out, er := e.run("ingest", dir)
	if c != 0 {
		t.Fatalf("exit %d: %s", c, er)
	}
	want := map[string]string{
		"2-empty.md": "empty file", "3-space.md": "empty file", "4-nul.md": "binary or invalid UTF-8",
		"5-bad.md": "binary or invalid UTF-8", "6-big.md": "file too large (",
	}
	if os.Getuid() != 0 {
		want["7-noperm.md"] = "unreadable:"
	}
	for f, reason := range want {
		found := false
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, f) && strings.Contains(l, "skipped") && strings.Contains(l, reason) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s should be skipped with %q:\n%s", f, reason, out)
		}
	}
	if !strings.Contains(out, "1-ok.md") || !strings.Contains(out, "ingested") || len(e.data().Items) != 1 {
		t.Errorf("the valid file must still be ingested:\n%s", out)
	}
	if !strings.Contains(out, "2000+") && !strings.Contains(out, "limit 1000") {
		t.Errorf("size message should show the limit:\n%s", out)
	}
}

func TestPanicIsolation(t *testing.T) { // TC-ING-020
	e := newEnv(t)
	dir := mkDir(t, map[string]string{
		"a.md": note("2026-09-01", "Sam Okafor", "- [ ] Sam to a"), "b.md": note("2026-09-01", "Sam Okafor", "- [ ] Sam to b"),
	})
	ParseHook = func(p string) {
		if strings.HasSuffix(p, "a.md") {
			panic("kaboom")
		}
	}
	defer func() { ParseHook = nil }()
	c, out, _ := e.run("ingest", dir)
	if c != 0 || !strings.Contains(out, "internal error: kaboom") || len(e.data().Items) != 1 {
		t.Errorf("%d\n%s", c, out)
	}
}

type corpus struct {
	e   *env
	out string
	d   *model.Data
}

func ingestCorpus(t *testing.T) *corpus {
	e := newEnv(t)
	c, out, er := e.run("ingest", notesDir)
	if c != 0 {
		t.Fatalf("exit %d: %s", c, er)
	}
	return &corpus{e, out, e.data()}
}

func TestCorpusTotals(t *testing.T) { // TC-ING-007, 013, 015, 019, 178, 215, 216; AC-01, 02, 05
	cp := ingestCorpus(t)
	for _, want := range []string{
		"Files: 35 scanned, 33 ingested, 2 skipped",
		"Items: 96 new, 0 updated, 0 unchanged, 23 merged",
		"Flagged: 7 ambiguous owner, 2 unassigned",
		"2026-09-09-notes-final-v2.md", "empty file", "scratch.md", "binary or invalid UTF-8",
	} {
		if !strings.Contains(cp.out, want) {
			t.Errorf("report missing %q:\n%s", want, cp.out)
		}
	}
	if strings.Contains(cp.out, "offsite-draft") {
		t.Error(".txt must not be scanned")
	}
	if len(cp.d.Items) != 96 {
		t.Fatalf("items: %d", len(cp.d.Items))
	}
	multi, kinds := 0, map[model.OwnerKind]int{}
	done := 0
	for _, it := range cp.d.Items {
		if len(it.Occurrences) > 1 {
			multi++
		}
		kinds[it.Owner.Kind]++
		if it.State == model.StateDone {
			done++
		}
		if strings.Contains(it.Description, "Book the venue") {
			t.Error("txt item leaked")
		}
	}
	if multi != 18 || kinds[model.OwnerKindPerson] != 84 || kinds[model.OwnerKindAmbiguous] != 7 ||
		kinds[model.OwnerKindGroup] != 3 || kinds[model.OwnerKindUnassigned] != 2 || kinds[model.OwnerKindUnknown] != 0 || done != 13 {
		t.Errorf("multi=%d kinds=%v done=%d", multi, kinds, done)
	}
	if len(cp.d.Notes) != 33 {
		t.Errorf("notes: %d", len(cp.d.Notes))
	}
}

func TestAcceptanceMergedItems(t *testing.T) { // TC-ING-160..177, AC-50
	d := ingestCorpus(t).d
	type row struct {
		owner, desc string
		occs        int
		done        bool
		due         string
	}
	rows := []row{
		{"Priya Nair", "send the revised quote to Acme", 3, true, "2026-09-11"},
		{"Rahul Mehta", "set up the staging environment", 2, true, "2026-09-08"},
		{"Sam Okafor", "confirm cloud budget with finance", 3, true, "2026-09-18"},
		{"Karan Joshi", "export last quarter invoices", 2, true, "2026-09-10"},
		{"Rahul Verma", "review the schema mapping doc", 2, false, "2026-09-07"},
		{"Anita Desai", "share updated wireframes", 2, false, "2026-09-24"},
		{"Rahul Mehta", "fix the pagination bug", 2, false, "2026-09-23"},
		{"Meera Iyer", "book the renewal call with Acme's CTO", 3, true, "2026-09-30"},
		{"Anita Desai", "finalise the welcome-email copy", 3, true, "2026-09-25"},
		{"Priya Shah", "write acceptance tests for the signup flow", 2, true, "2026-09-18"},
		{"Rahul Verma", "estimate SSO work", 2, false, "2026-09-28"},
		{"Lena Fischer", "collect 5 customer quotes for the landing page", 2, false, "2026-10-02"},
		{"Meera Iyer", "send Acme the procurement form", 2, true, "2026-09-25"},
		{"Karan Joshi", "approve the Q4 cloud spend", 2, true, "2026-10-02"},
		{"Priya Nair", "notify customers about the maintenance window", 2, true, "2026-10-05"},
		{"Karan Joshi", "freeze invoice edits from 9 Oct", 2, false, ""},
		{"Rahul Mehta", "deploy the beta to staging", 3, true, "2026-10-07"},
		{"Priya Nair", "prepare the renewal one-pager", 2, false, "2026-10-02"},
	}
	for _, r := range rows {
		it := findItem(t, d, r.owner, r.desc)
		if len(it.Occurrences) != r.occs || (it.State == model.StateDone) != r.done || string(it.Due.Date) != r.due {
			t.Errorf("%s: %s -> occs=%d state=%s due=%q; want occs=%d done=%v due=%q", r.owner, r.desc, len(it.Occurrences), it.State, it.Due.Date, r.occs, r.done, r.due)
		}
	}
	if it := findItem(t, d, "Karan Joshi", "refund affected customers"); len(it.Occurrences) != 1 || it.Due.Date != "" || it.State != model.StateOpen {
		t.Errorf("refund item: %+v", it)
	}
	// near-duplicates stay separate (AC-51)
	findItem(t, d, "Anita Desai", "share first wireframes")
	findItem(t, d, "Anita Desai", "share updated wireframes")
	findItem(t, d, "Rahul Verma", "fix the top three critical bugs")
	for _, k := range []string{"pull Acme's usage report for the last 6 months", "share the usage report with Meera"} {
		findItem(t, d, "Lena Fischer", k)
	}
	findItem(t, d, "(unassigned)", "update the CRM notes")
	findItem(t, d, "Lena Fischer", "update the Acme account notes")
	// done-only items (AC-52)
	for _, p := range [][2]string{{"Karan Joshi", "revoke access for the two ex-contractors"}, {"Lena Fischer", "update the Acme account notes"}} {
		if it := findItem(t, d, p[0], p[1]); it.State != model.StateDone {
			t.Errorf("%v must be done", p)
		}
	}
}
