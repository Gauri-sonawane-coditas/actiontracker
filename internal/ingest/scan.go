package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"actiontrack/internal/core/errs"
)

// ignoredEntry is a directory entry that is not a candidate note.
type ignoredEntry struct {
	name   string
	reason string
}

// discover lists the candidate notes of folder in lexicographic order
// (SP-ING-03): direct children that are regular files with a .md extension
// (case-insensitive). Symlinks to regular files are followed (CL-13).
func discover(folder string) (dir string, cands []string, ignored []ignoredEntry, err error) {
	dir, err = filepath.Abs(folder)
	if err != nil {
		return "", nil, nil, errs.Invalidf("cannot read folder '%s': %v", folder, err)
	}
	fi, serr := os.Stat(dir)
	if serr != nil {
		return "", nil, nil, errs.Invalidf("cannot read folder '%s': %s", folder, osReason(serr))
	}
	if !fi.IsDir() {
		return "", nil, nil, errs.Invalidf("cannot read folder '%s': not a directory", folder)
	}
	entries, rerr := os.ReadDir(dir) // sorted by file name
	if rerr != nil {
		return "", nil, nil, errs.Invalidf("cannot read folder '%s': %s", folder, osReason(rerr))
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.EqualFold(filepath.Ext(name), ".md") {
			ignored = append(ignored, ignoredEntry{name, "not a .md file"})
			continue
		}
		full := filepath.Join(dir, name)
		if info, serr := os.Stat(full); serr == nil && !info.Mode().IsRegular() {
			ignored = append(ignored, ignoredEntry{name, "not a regular file"})
			continue
		}
		cands = append(cands, full) // a dangling symlink is skipped later as unreadable
	}
	return dir, cands, ignored, nil
}

// osReason extracts the short OS error text ("permission denied").
func osReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// gate reads a candidate and applies the skip rules in order (SP-ING-04).
// A non-empty reason means the file is skipped.
func gate(path string, limit int64) (data []byte, reason string) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, "unreadable: " + osReason(err)
	}
	if info.Size() > limit {
		return nil, fmt.Sprintf("file too large (%d bytes > limit %d)", info.Size(), limit)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, "unreadable: " + osReason(err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, "empty file"
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil, "binary or invalid UTF-8"
	}
	return data, ""
}
