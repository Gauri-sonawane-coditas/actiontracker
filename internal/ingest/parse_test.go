package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"actiontrack/internal/core/model"
)

const notesDir = "../../notes"

func parseCorpus(t *testing.T, name string) *ParsedNote {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(notesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return ParseNote("/notes/"+name, b, true)
}

func parseText(name, text string) *ParsedNote { return ParseNote("/n/"+name, []byte(text), true) }

func hasWarning(pn *ParsedNote, sub string) bool {
	for _, w := range pn.Record.Warnings {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func TestMetadataHeadingStyle(t *testing.T) { // TC-ING-022
	pn := parseCorpus(t, "2026-09-01-quote-portal-kickoff.md")
	r := pn.Record
	if r.Title != "Quote portal kickoff" || r.Date != "2026-09-01" || len(r.Attendees) != 4 || r.Attendees[0] != "Priya Nair" {
		t.Errorf("%+v", r)
	}
	if len(pn.Occs) != 4 {
		t.Errorf("occurrences: %d", len(pn.Occs))
	}
	for _, o := range pn.Occs {
		if o.Checked {
			t.Error("all open")
		}
	}
}

func TestMetadataFrontMatter(t *testing.T) { // TC-ING-023, 024
	pn := parseCorpus(t, "2026-09-16-standup.md")
	r := pn.Record
	if r.Title != "Team standup" || r.Date != "2026-09-16" || len(r.Attendees) != 3 || r.Attendees[2] != "Meera Iyer" {
		t.Errorf("%+v", r)
	}
	pn = parseCorpus(t, "2026-09-30-standup.md")
	r = pn.Record
	if r.Title != "Team standup" || r.Date != "2026-09-30" || len(r.Attendees) != 3 || len(pn.Occs) != 2 {
		t.Errorf("%+v occs=%d", r, len(pn.Occs))
	}
	if len(r.Warnings) != 0 {
		t.Errorf("no warnings expected: %v", r.Warnings)
	}
}

func TestMeetingDateFormats(t *testing.T) { // TC-ING-025..028
	if d := parseCorpus(t, "2026-09-09-qa-standup.md").Record.Date; d != "2026-09-09" {
		t.Errorf("long date: %s", d)
	}
	pn := parseCorpus(t, "2026-09-14-onboarding-flow-design.md")
	if pn.Record.Date != "2026-09-14" || len(pn.Record.Warnings) != 0 {
		t.Errorf("weekday+long: %+v", pn.Record)
	}
	if d := parseText("2026-09-09-x.md", "# Meeting: X\nDate: September 9, 2026\n").Record.Date; d != "2026-09-09" {
		t.Errorf("Month D, YYYY: %s", d)
	}
	pn = parseText("2026-09-14-x.md", "# Meeting: X\nDate: Tuesday, 14 September 2026\n")
	if pn.Record.Date != "2026-09-14" || !hasWarning(pn, "weekday 'Tuesday' does not match 2026-09-14") {
		t.Errorf("%+v", pn.Record)
	}
}

func TestMeetingDateFallbacks(t *testing.T) { // TC-ING-029..032
	pn := parseCorpus(t, "2026-10-03-sales-pipeline.md")
	if pn.Record.Date != "2026-10-03" || !pn.Record.DateFlags.Has(model.FlagMeetingDateInferred) || !hasWarning(pn, "inferred 2026-10-03") {
		t.Errorf("%+v", pn.Record)
	}
	pn = parseCorpus(t, "untitled.md")
	if pn.Record.Date != "" || !pn.Record.DateFlags.Has(model.FlagMeetingDateUnknown) || !hasWarning(pn, "no meeting date found") {
		t.Errorf("%+v", pn.Record)
	}
	if pn.Record.Title != "untitled" || !hasWarning(pn, "no title found") || !hasWarning(pn, "no attendees listed") { // TC-ING-033
		t.Errorf("%+v", pn.Record)
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-02\n")
	if pn.Record.Date != "2026-09-02" || !hasWarning(pn, "differs from header date") {
		t.Errorf("%+v", pn.Record)
	}
	pn = parseText("2026-02-28-x.md", "# Meeting: X\nDate: 2026-02-30\n")
	if pn.Record.Date != "2026-02-28" || !pn.Record.DateFlags.Has(model.FlagMeetingDateInferred) {
		t.Errorf("%+v", pn.Record)
	}
	// Date line beyond line 20 is ignored (CL-05)
	text := "# Meeting: X\n" + strings.Repeat("filler\n", 24) + "Date: 2026-09-05\n"
	pn = parseText("2026-09-01-x.md", text)
	if pn.Record.Date != "2026-09-01" || !pn.Record.DateFlags.Has(model.FlagMeetingDateInferred) {
		t.Errorf("TC-ING-038: %+v", pn.Record)
	}
}

func TestMissingAttendees(t *testing.T) { // TC-ING-034
	pn := parseCorpus(t, "2026-09-23-standup.md")
	if len(pn.Record.Attendees) != 0 || !hasWarning(pn, "no attendees listed") || len(pn.Occs) != 2 {
		t.Errorf("%+v", pn.Record)
	}
}

func TestFrontMatterEdgeCases(t *testing.T) { // TC-ING-036, 037
	pn := parseText("2026-09-01-x.md", "---\ntitle: [unclosed\n---\n# Meeting: X\nDate: 2026-09-01\n- [ ] Sam to a\n")
	if !hasWarning(pn, "front matter is not valid YAML") || pn.Record.Title != "X" || pn.Record.Date != "2026-09-01" || len(pn.Occs) != 1 {
		t.Errorf("%+v occs=%d", pn.Record, len(pn.Occs))
	}
	pn = parseText("2026-09-01-x.md", "---\n# Meeting: X\nDate: 2026-09-01\n- [ ] Sam to a\n")
	if len(pn.Occs) != 1 || hasWarning(pn, "front matter") {
		t.Errorf("unclosed front matter is plain text: %+v", pn.Record)
	}
}

func TestCRLFAndBOM(t *testing.T) { // TC-ING-039, 040
	b, _ := os.ReadFile(filepath.Join(notesDir, "2026-10-02-finance-sync.md"))
	crlf := ParseNote("/n/2026-10-02-finance-sync.md", b, false)
	lf := ParseNote("/n/2026-10-02-finance-sync.md", []byte(strings.ReplaceAll(string(b), "\r\n", "\n")), false)
	if len(crlf.Occs) != 4 || len(lf.Occs) != 4 {
		t.Fatalf("occs %d %d", len(crlf.Occs), len(lf.Occs))
	}
	for i := range crlf.Occs {
		a, c := crlf.Occs[i], lf.Occs[i]
		if strings.Contains(a.Raw, "\r") || a.Raw != c.Raw || a.Description != c.Description || a.Due.Date != c.Due.Date {
			t.Errorf("row %d differs: %+v vs %+v", i, a, c)
		}
	}
	if crlf.Record.Title != "Finance sync" || crlf.Record.Date != "2026-10-02" {
		t.Errorf("%+v", crlf.Record)
	}
	b, _ = os.ReadFile(filepath.Join(notesDir, "2026-09-08-quote-portal-weekly.md"))
	withBOM := ParseNote("/n/2026-09-08-quote-portal-weekly.md", append([]byte("\xef\xbb\xbf"), b...), false)
	if withBOM.Record.Title != "Quote portal weekly" || len(withBOM.Occs) != 4 {
		t.Errorf("BOM: %+v", withBOM.Record)
	}
	for _, o := range withBOM.Occs {
		if strings.Contains(o.Description, "—") {
			t.Errorf("the dash must not stay in the description: %q", o.Description)
		}
	}
}

func TestDetectionKinds(t *testing.T) { // TC-ING-041..048
	pn := parseCorpus(t, "2026-09-30-q4-offsite.md")
	if len(pn.Occs) != 9 {
		t.Fatalf("offsite occurrences = %d", len(pn.Occs))
	}
	kinds := map[string]int{}
	for _, o := range pn.Occs {
		kinds[o.Kind]++
	}
	if kinds[model.KindTask] != 7 || kinds[model.KindAction] != 1 || kinds[model.KindTable] != 1 {
		t.Errorf("kinds: %v", kinds)
	}
	byOwner := map[string]model.Occurrence{}
	for _, o := range pn.Occs {
		byOwner[o.OwnerText+"|"+o.Description] = o
	}
	if o := byOwner["Karan|validate targets against the budget"]; o.Due.Date != "2026-10-05" || o.Checked {
		t.Errorf("nested: %+v", o)
	}
	if o := byOwner["Karan|circulate the offsite summary"]; o.Kind != model.KindAction || o.Due.Date != "2026-10-01" {
		t.Errorf("ACTION line: %+v", o)
	}
	if o := byOwner["Anita|Refresh the brand kit"]; o.Kind != model.KindTable || o.Due.Date != "2026-10-09" || o.Checked {
		t.Errorf("table row: %+v", o)
	}
	for _, k := range []string{"Meera|finalise the Q4 sales targets", "Lena|run the customer survey, results", "Sam|propose the on-call rotation"} {
		if _, ok := byOwner[k]; !ok {
			t.Errorf("missing %q", k)
		}
	}
	fin := parseCorpus(t, "2026-10-02-finance-sync.md")
	if !fin.Occs[0].Checked || fin.Occs[1].Checked || fin.Occs[0].Kind != model.KindTask {
		t.Errorf("[X] must be checked: %+v", fin.Occs[0])
	}
}

func TestExcludedRegions(t *testing.T) { // TC-ING-052..057
	inc := parseCorpus(t, "2026-09-21-incident-review.md")
	if len(inc.Occs) != 4 {
		t.Errorf("incident review: %d", len(inc.Occs))
	}
	for _, o := range inc.Occs {
		if strings.Contains(o.Raw, ">") {
			t.Errorf("blockquoted line leaked: %q", o.Raw)
		}
		if o.Description == "refund affected customers" && o.Due.Date != "" {
			t.Error("refund action has no due date")
		}
	}
	sec := parseCorpus(t, "2026-10-09-security-review.md")
	if len(sec.Occs) != 4 {
		t.Errorf("security review: %d", len(sec.Occs))
	}
	for _, o := range sec.Occs {
		if strings.Contains(o.Raw, "hardware tokens") || strings.Contains(o.Raw, "Owner to remediate") {
			t.Errorf("excluded line leaked: %q", o.Raw)
		}
	}
	pn := parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\n<!--\n- [ ] Sam to hidden\n-->- [ ] Sam to ok\n~~~\n- [ ] Sam to tilde\n~~~\n- [ ] Sam to visible\n```\n- [ ] Sam to unclosed\n- [ ] Sam to also hidden\n")
	var got []string
	for _, o := range pn.Occs {
		got = append(got, o.Description)
	}
	if strings.Join(got, ",") != "ok,visible" {
		t.Errorf("regions: %v", got)
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\n```\n| Owner | Action |\n|---|---|\n| Sam | hidden |\n```\n")
	if len(pn.Occs) != 0 {
		t.Error("table in a code fence must be ignored")
	}
}

func TestTables(t *testing.T) { // TC-ING-048..051, 135
	pn := parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\n\n| Name | Role |\n|---|---|\n| Sam | Dev |\n")
	if len(pn.Occs) != 0 {
		t.Error("non-action table")
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\n\n| Owner | Action | Due | Status |\n|---|---|---|---|\n| Sam | one | 2026-10-09 | done |\n| Anita | two | TBD | open |\n| Lena | three by Friday | | Complete |\n|  | four | | |\n")
	if len(pn.Occs) != 4 {
		t.Fatalf("rows: %d", len(pn.Occs))
	}
	o := pn.Occs
	if !o[0].Checked || o[0].Due.Date != "2026-10-09" || o[1].Checked || o[1].Due.Date != "" || !o[1].Due.Flags.Has(model.FlagDateUnresolved) {
		t.Errorf("%+v %+v", o[0], o[1])
	}
	if !o[2].Checked || o[2].Description != "three by Friday" || o[2].Due.Date != "" { // Due column present but empty → no due
		t.Errorf("%+v", o[2])
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\n\n| Owner | Task |\n|---|---|\n| Lena | three by Friday |\n")
	if len(pn.Occs) != 1 || pn.Occs[0].Description != "three" || pn.Occs[0].Due.Date != "2026-09-04" { // no Due column → extraction on the task cell
		t.Errorf("%+v", pn.Occs)
	}
	if o[3].OwnerText != "" {
		t.Error("empty owner cell is unassigned")
	}
}

func TestDetectionEdgeCases(t *testing.T) { // TC-ING-055..060
	pn := parseCorpus(t, "untitled.md")
	if len(pn.Occs) != 2 || pn.Occs[0].OwnerText != "Sam" || pn.Occs[1].DueText != "by Friday" || pn.Occs[1].Due.Date != "" || !pn.Occs[1].Due.Flags.Has(model.FlagDateUnresolved) {
		t.Errorf("untitled: %+v", pn.Occs)
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\nSee [ ] in the doc\n- [] Sam to x\n- [ ]\n- [ ]Sam to y\n- [ ] Remember the milk\naction: Sam to lower\n")
	if len(pn.Occs) != 2 {
		t.Fatalf("occurrences: %d", len(pn.Occs))
	}
	if pn.Occs[0].OwnerText != "" || pn.Occs[0].Description != "Remember the milk" { // FR-EXT-26
		t.Errorf("%+v", pn.Occs[0])
	}
	if pn.Occs[1].Kind != model.KindAction || pn.Occs[1].OwnerText != "Sam" {
		t.Errorf("%+v", pn.Occs[1])
	}
	if !hasWarning(pn, "empty checklist item ignored") {
		t.Error("empty item must warn")
	}
	pn = parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\nOnly prose here.\n")
	if len(pn.Occs) != 0 || len(pn.Record.Warnings) != 1 { // no attendees warning only
		t.Errorf("%+v", pn.Record)
	}
}

func TestLongLine(t *testing.T) { // TC-ING-226
	long := strings.Repeat("x", 200*1024)
	pn := parseText("2026-09-01-x.md", "# Meeting: X\nDate: 2026-09-01\n"+long+"\n- [ ] Sam to survive\n")
	if len(pn.Occs) != 1 {
		t.Errorf("occs: %d", len(pn.Occs))
	}
}

func TestEveryCorpusFileParsesWithoutPanic(t *testing.T) {
	entries, _ := os.ReadDir(notesDir)
	total := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(notesDir, e.Name()))
		if len(strings.TrimSpace(string(b))) == 0 || strings.ContainsRune(string(b), 0) {
			continue
		}
		total += len(ParseNote("/n/"+e.Name(), b, true).Occs)
	}
	if total != 119 {
		t.Errorf("total occurrences = %d, want 119 (analysis figure)", total)
	}
}
