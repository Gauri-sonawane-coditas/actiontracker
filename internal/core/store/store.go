// Package store implements the single-file JSON store: location, stable
// encoding, strict load, atomic save with backup, and writer locking
// (core SP-CORE-12..17).
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
)

// DefaultPath returns the default store location for the current OS
// (SP-CORE-12). getenv and home are injectable for tests.
func DefaultPath(getenv func(string) string, home string) string {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "actiontrack", "store.json")
	case "windows":
		base := getenv("LocalAppData")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(base, "actiontrack", "store.json")
	default:
		base := getenv("XDG_DATA_HOME")
		if base == "" {
			base = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(base, "actiontrack", "store.json")
	}
}

// ResolvePath applies the precedence --store flag, ACTIONTRACK_STORE, default.
func ResolvePath(flagVal string, getenv func(string) string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := getenv("ACTIONTRACK_STORE"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	return DefaultPath(getenv, home)
}

// Exists reports whether the store file exists.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Load reads the store. A missing file is an empty store (NFR-STO-04). A
// newer schema, unreadable file or invalid content is a runtime error and the
// file is never modified (SP-CORE-14).
func Load(path string) (*model.Data, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return model.NewData(), nil
	}
	if err != nil {
		return nil, errs.Runtimef("cannot read store '%s': %v", path, err)
	}
	var head struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, corrupt(path, err)
	}
	if head.SchemaVersion > model.SchemaVersion {
		return nil, errs.Runtimef("store '%s' was written by a newer actiontrack (schema %d; this build supports %d)",
			path, head.SchemaVersion, model.SchemaVersion)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	d := &model.Data{}
	if err := dec.Decode(d); err != nil {
		return nil, corrupt(path, err)
	}
	if dec.More() {
		return nil, corrupt(path, errors.New("unexpected data after the JSON document"))
	}
	if d.SchemaVersion != model.SchemaVersion || d.NextID < 1 {
		return nil, corrupt(path, fmt.Errorf("invalid schema_version or next_id"))
	}
	seen := map[int]bool{}
	for _, it := range d.Items {
		if it.ID < 1 || seen[it.ID] || it.ID >= d.NextID {
			return nil, corrupt(path, fmt.Errorf("invalid or duplicate item id %d", it.ID))
		}
		seen[it.ID] = true
	}
	d.Normalize()
	return d, nil
}

func corrupt(path string, err error) error {
	msg := fmt.Sprintf("store '%s' is corrupt or unreadable: %v", path, err)
	if Exists(path + ".bak") {
		msg += fmt.Sprintf(". A backup exists; to restore it copy '%s.bak' over '%s'", path, path)
	}
	return errs.Runtimef("%s", msg)
}

// Encode produces the stable, pretty-printed document (SP-CORE-13).
func Encode(d *model.Data) ([]byte, error) {
	d.Normalize()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// FaultHook lets tests simulate a crash after the temporary file is written.
var FaultHook func() error

// Save writes the store atomically (SP-CORE-15): temp file in the same
// directory, fsync, backup of the previous store, rename. If the encoded
// document equals the file on disk nothing is written and changed is false.
// On failure the previous store is left unchanged.
func Save(path string, d *model.Data) (changed bool, err error) {
	b, err := Encode(d)
	if err != nil {
		return false, errs.Runtimef("cannot encode store: %v", err)
	}
	old, rerr := os.ReadFile(path)
	exists := rerr == nil
	if exists && bytes.Equal(old, b) {
		return false, nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, errs.Runtimef("cannot create store directory '%s': %v", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".store-*.tmp")
	if err != nil {
		return false, errs.Runtimef("cannot write store '%s': %v", path, err)
	}
	tmpName := tmp.Name()
	cleanup := func() { tmp.Close(); os.Remove(tmpName) }
	if _, err := tmp.Write(b); err != nil {
		cleanup()
		return false, errs.Runtimef("cannot write store '%s': %v", path, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return false, errs.Runtimef("cannot write store '%s': %v", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return false, errs.Runtimef("cannot write store '%s': %v", path, err)
	}
	if FaultHook != nil {
		if err := FaultHook(); err != nil {
			os.Remove(tmpName)
			return false, errs.Runtimef("cannot write store '%s': %v", path, err)
		}
	}
	if exists {
		if err := writeFileSync(path+".bak", old); err != nil {
			os.Remove(tmpName)
			return false, errs.Runtimef("cannot write backup '%s.bak': %v", path, err)
		}
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return false, errs.Runtimef("cannot replace store '%s': %v", path, err)
	}
	syncDir(dir)
	return true, nil
}

func writeFileSync(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, bytes.NewReader(b)); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func syncDir(dir string) {
	if runtime.GOOS == "windows" {
		return
	}
	if f, err := os.Open(dir); err == nil {
		f.Sync()
		f.Close()
	}
}

// AllocID returns the next item ID and advances the counter. IDs are never
// reused (SP-CORE-16).
func AllocID(d *model.Data) int {
	id := d.NextID
	d.NextID++
	return id
}
