// Package datearg parses dates typed on the command line (core SP-CORE-07a).
package datearg

import (
	"strings"

	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
)

// Parse accepts a strict YYYY-MM-DD date, or "today" / "tomorrow"
// (case-insensitive). Anything else, including impossible dates, is a usage
// error naming flag.
func Parse(flag, s string, today model.Date) (model.Date, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "today":
		return today, nil
	case "tomorrow":
		return today.AddDays(1), nil
	}
	if d, ok := model.ParseDate(s); ok {
		return d, nil
	}
	return "", errs.Invalidf("invalid date '%s' for %s; use YYYY-MM-DD, today or tomorrow", s, flag)
}
