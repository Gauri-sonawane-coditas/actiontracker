package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
)

func tmpStore(t *testing.T) string { return filepath.Join(t.TempDir(), "sub", "store.json") }

func sample() *model.Data {
	d := model.NewData()
	d.Notes = []model.NoteRecord{{Path: "/n/a.md", Title: "A", Attendees: []string{"Sam Okafor"}}}
	d.Items = []model.Item{{ID: 1, Key: "k", State: model.StateOpen, Description: "x"}}
	d.NextID = 2
	return d
}

func code(err error) int { return errs.ExitCode(err) }

func TestPathPrecedence(t *testing.T) { // TC-CORE-30..32
	env := map[string]string{"ACTIONTRACK_STORE": "b.json"}
	get := func(k string) string { return env[k] }
	if ResolvePath("a.json", get) != "a.json" {
		t.Error("flag should win")
	}
	if ResolvePath("", get) != "b.json" {
		t.Error("env should be used")
	}
	p := DefaultPath(func(k string) string {
		if k == "XDG_DATA_HOME" {
			return "/x"
		}
		return ""
	}, "/home/u")
	if p != "/x/actiontrack/store.json" {
		t.Errorf("XDG path: %s", p)
	}
	if p := DefaultPath(func(string) string { return "" }, "/home/u"); p != "/home/u/.local/share/actiontrack/store.json" {
		t.Errorf("fallback path: %s", p)
	}
}

func TestMissingStoreIsEmpty(t *testing.T) { // TC-CORE-35
	p := tmpStore(t)
	d, err := Load(p)
	if err != nil || d.NextID != 1 || len(d.Items) != 0 {
		t.Fatalf("%v %v", d, err)
	}
	if Exists(p) || Exists(filepath.Dir(p)) {
		t.Error("load must not create anything")
	}
}

func TestSaveLoadRoundTripAndHeader(t *testing.T) { // TC-CORE-02, 33, 39
	p := tmpStore(t)
	changed, err := Save(p, sample())
	if err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), `"schema_version": 1`) || !strings.Contains(string(b), `"next_id": 2`) {
		t.Errorf("header missing:\n%s", b)
	}
	d, err := Load(p)
	if err != nil || d.Items[0].Description != "x" || d.Notes[0].Attendees[0] != "Sam Okafor" {
		t.Fatalf("round trip: %+v %v", d, err)
	}
}

func TestSaveIsByteStableAndIdempotent(t *testing.T) { // TC-CORE-34
	a, b := tmpStore(t), tmpStore(t)
	d1 := sample()
	d1.Items = append(d1.Items, model.Item{ID: 2, Key: "k2", State: model.StateOpen})
	d1.NextID = 3
	d2 := sample()
	d2.Items = []model.Item{{ID: 2, Key: "k2", State: model.StateOpen}, {ID: 1, Key: "k", State: model.StateOpen, Description: "x"}}
	d2.NextID = 3
	Save(a, d1)
	Save(b, d2)
	ba, _ := os.ReadFile(a)
	bb, _ := os.ReadFile(b)
	if string(ba) != string(bb) {
		t.Error("same content must encode identically regardless of insertion order")
	}
	if changed, _ := Save(a, d1); changed {
		t.Error("saving identical content must not write")
	}
	if Exists(a + ".bak") {
		t.Error("no backup should be taken when nothing changed")
	}
}

func TestNewerSchemaAndCorrupt(t *testing.T) { // TC-CORE-36..38
	p := tmpStore(t)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(`{"schema_version": 99, "next_id": 1, "notes": [], "items": []}`), 0o644)
	before, _ := os.ReadFile(p)
	if _, err := Load(p); err == nil || code(err) != 1 || !strings.Contains(err.Error(), "newer") {
		t.Errorf("newer schema: %v", err)
	}
	os.WriteFile(p, []byte(`{"schema_version": 1, "next_id": 2, "notes": [`), 0o644)
	if _, err := Load(p); err == nil || code(err) != 1 || !strings.Contains(err.Error(), p) {
		t.Errorf("corrupt: %v", err)
	}
	if strings.Contains(err2(Load(p)), ".bak") {
		t.Error("no backup exists, so no restore hint")
	}
	os.WriteFile(p+".bak", []byte(`{}`), 0o644)
	if !strings.Contains(err2(Load(p)), ".bak") {
		t.Error("restore hint expected when a backup exists")
	}
	os.WriteFile(p, before, 0o644)
	Load(p)
	after, _ := os.ReadFile(p)
	if string(after) != string(before) {
		t.Error("load must never modify the file")
	}
	// unknown flag inside a stored item → structurally invalid
	os.WriteFile(p, []byte(`{"schema_version":1,"next_id":2,"notes":[],"items":[{"id":1,"flags":["foo"]}]}`), 0o644)
	if _, err := Load(p); err == nil {
		t.Error("unknown flag in store must fail the load")
	}
}

func err2(_ *model.Data, err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestBackupOnSave(t *testing.T) { // TC-CORE-40
	p := tmpStore(t)
	Save(p, sample())
	v1, _ := os.ReadFile(p)
	d := sample()
	d.Items[0].Description = "changed"
	Save(p, d)
	bak, _ := os.ReadFile(p + ".bak")
	if string(bak) != string(v1) {
		t.Error(".bak must hold the previous version")
	}
	cur, _ := os.ReadFile(p)
	if !strings.Contains(string(cur), "changed") {
		t.Error("store must hold the new version")
	}
}

func TestWriteFailureLeavesStoreIntact(t *testing.T) { // TC-CORE-41
	if os.Getuid() == 0 {
		t.Skip("permissions are not enforced for root")
	}
	p := tmpStore(t)
	Save(p, sample())
	v1, _ := os.ReadFile(p)
	dir := filepath.Dir(p)
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	d := sample()
	d.Items[0].Description = "v2"
	_, err := Save(p, d)
	if err == nil || code(err) != 1 {
		t.Fatalf("expected runtime error, got %v", err)
	}
	cur, _ := os.ReadFile(p)
	if string(cur) != string(v1) {
		t.Error("store must be unchanged")
	}
	os.Chmod(dir, 0o755)
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestCrashBeforeRename(t *testing.T) { // TC-CORE-42
	p := tmpStore(t)
	Save(p, sample())
	v1, _ := os.ReadFile(p)
	FaultHook = func() error { return errors.New("simulated crash") }
	defer func() { FaultHook = nil }()
	d := sample()
	d.Items[0].Description = "v2"
	if _, err := Save(p, d); err == nil {
		t.Fatal("expected failure")
	}
	cur, _ := os.ReadFile(p)
	if string(cur) != string(v1) {
		t.Error("store must still be the previous valid version")
	}
	if _, err := Load(p); err != nil {
		t.Errorf("store must still load: %v", err)
	}
}

func TestIDsNeverReused(t *testing.T) { // TC-CORE-43, 44
	d := model.NewData()
	if AllocID(d) != 1 || AllocID(d) != 2 || AllocID(d) != 3 || d.NextID != 4 {
		t.Error("IDs must increase")
	}
	d.Items = []model.Item{{ID: 1}, {ID: 2}, {ID: 3, Orphaned: true}}
	if AllocID(d) != 4 {
		t.Error("an orphaned item's ID must not be reused")
	}
}

func TestLocking(t *testing.T) { // TC-CORE-45, 46
	p := tmpStore(t)
	old := LockWait
	LockWait = 300 * time.Millisecond
	defer func() { LockWait = old }()
	rel, err := Lock(p)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = Lock(p)
	if err == nil || code(err) != 1 || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("second writer must fail: %v", err)
	}
	if time.Since(start) < 250*time.Millisecond {
		t.Error("second writer should wait before failing")
	}
	// readers do not lock
	Save(p, sample())
	if _, err := Load(p); err != nil {
		t.Errorf("reader blocked: %v", err)
	}
	rel()
	rel2, err := Lock(p)
	if err != nil {
		t.Fatalf("lock must be free after release: %v", err)
	}
	rel2()
}
