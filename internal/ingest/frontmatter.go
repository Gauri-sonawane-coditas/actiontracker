package ingest

import (
	"fmt"
	"regexp"
	"strings"
)

// fmData holds the few front-matter keys ingest reads (SP-ING-08).
type fmData struct {
	title        string
	date         string
	attendees    []string
	hasTitle     bool
	hasDate      bool
	hasAttendees bool
}

var (
	fmKeyRe  = regexp.MustCompile(`^([A-Za-z_][\w-]*)\s*:\s*(.*)$`)
	fmItemRe = regexp.MustCompile(`^\s+-\s+(.*)$`)
)

// parseFrontMatter reads the lines between the two "---" delimiters. It
// supports exactly what meeting notes use: "key: value" scalars, quoted
// strings, flow lists "[a, b]" and block lists. Anything malformed (an
// unclosed bracket or quote, a line that is neither key nor list item) is an
// error, so the caller can warn and fall back to heading-style parsing.
func parseFrontMatter(lines []string) (fmData, error) {
	var fm fmData
	lastKey := ""
	for n, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if m := fmItemRe.FindStringSubmatch(line); m != nil && lastKey != "" {
			if lastKey == "attendees" {
				v, err := scalar(m[1])
				if err != nil {
					return fm, fmt.Errorf("line %d: %v", n+1, err)
				}
				fm.attendees = append(fm.attendees, v)
			}
			continue
		}
		m := fmKeyRe.FindStringSubmatch(line)
		if m == nil {
			return fm, fmt.Errorf("line %d is not 'key: value'", n+1)
		}
		key := strings.ToLower(m[1])
		val := strings.TrimSpace(m[2])
		lastKey = key
		switch key {
		case "title", "date":
			v, err := scalar(val)
			if err != nil {
				return fm, fmt.Errorf("line %d: %v", n+1, err)
			}
			if key == "title" {
				fm.title, fm.hasTitle = v, true
			} else {
				fm.date, fm.hasDate = v, true
			}
		case "attendees":
			fm.hasAttendees = true
			fm.attendees = nil
			switch {
			case val == "":
				// block list follows
			case strings.HasPrefix(val, "["):
				if !strings.HasSuffix(val, "]") {
					return fm, fmt.Errorf("line %d: unclosed '['", n+1)
				}
				for _, part := range strings.Split(val[1:len(val)-1], ",") {
					if strings.TrimSpace(part) == "" {
						continue
					}
					v, err := scalar(part)
					if err != nil {
						return fm, fmt.Errorf("line %d: %v", n+1, err)
					}
					fm.attendees = append(fm.attendees, v)
				}
			default:
				for _, part := range strings.Split(val, ",") {
					if strings.TrimSpace(part) == "" {
						continue
					}
					v, err := scalar(part)
					if err != nil {
						return fm, fmt.Errorf("line %d: %v", n+1, err)
					}
					fm.attendees = append(fm.attendees, v)
				}
			}
		default:
			// other keys are ignored, but flow collections must still be balanced
			if strings.HasPrefix(val, "[") && !strings.HasSuffix(val, "]") {
				return fm, fmt.Errorf("line %d: unclosed '['", n+1)
			}
		}
	}
	return fm, nil
}

// scalar unquotes a YAML scalar and rejects unbalanced quotes or brackets.
func scalar(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '"', '\'':
		if len(s) < 2 || s[len(s)-1] != s[0] {
			return "", fmt.Errorf("unclosed quote in %q", s)
		}
		return s[1 : len(s)-1], nil
	case '[', '{':
		return "", fmt.Errorf("unexpected collection %q", s)
	}
	return s, nil
}
