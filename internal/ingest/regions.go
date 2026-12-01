package ingest

import "strings"

// lineInfo is the scanner's view of one line (SP-ING-14).
type lineInfo struct {
	eff      string // the line with HTML comments removed
	excluded string // "" or the region name: front matter, code block, comment, blockquote
}

// scanRegions walks the lines top to bottom and marks every line that lies in
// an excluded region. Lines before start are front matter. Fenced-code state
// is evaluated first, so inside a fence comment markers and ">" are ordinary
// text.
func scanRegions(lines []string, start int) []lineInfo {
	infos := make([]lineInfo, len(lines))
	for i := 0; i < start && i < len(lines); i++ {
		infos[i].excluded = "front matter"
	}
	inFence, inComment := false, false
	var fch byte
	flen := 0
	for i := start; i < len(lines); i++ {
		l := lines[i]
		trimmed := strings.TrimLeft(l, " \t")
		if inFence {
			if closesFence(trimmed, fch, flen) {
				inFence = false
			}
			infos[i].excluded = "code block"
			continue
		}
		if !inComment {
			if ch, n := fenceOpen(trimmed); n >= 3 {
				inFence, fch, flen = true, ch, n
				infos[i].excluded = "code block"
				continue
			}
		}
		eff, touched := stripComments(l, &inComment)
		if touched && strings.TrimSpace(eff) == "" {
			infos[i].excluded = "comment"
			continue
		}
		infos[i].eff = eff
		if strings.HasPrefix(strings.TrimLeft(eff, " \t"), ">") {
			infos[i].excluded = "blockquote"
		}
	}
	return infos
}

func fenceOpen(trimmed string) (byte, int) {
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	return ch, n
}

func closesFence(trimmed string, ch byte, flen int) bool {
	c, n := fenceOpen(trimmed)
	return c == ch && n >= flen && strings.TrimSpace(trimmed[n:]) == ""
}

// stripComments removes HTML comment spans from a line, carrying the
// "inside a multi-line comment" state across lines. touched reports whether
// any part of the line was inside a comment.
func stripComments(l string, inComment *bool) (eff string, touched bool) {
	var sb strings.Builder
	rest := l
	for {
		if *inComment {
			touched = true
			idx := strings.Index(rest, "-->")
			if idx < 0 {
				return sb.String(), true
			}
			rest = rest[idx+3:]
			*inComment = false
			continue
		}
		idx := strings.Index(rest, "<!--")
		if idx < 0 {
			sb.WriteString(rest)
			return sb.String(), touched
		}
		sb.WriteString(rest[:idx])
		touched = true
		rest = rest[idx+4:]
		*inComment = true
	}
}
