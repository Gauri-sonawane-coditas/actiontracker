// Package clock resolves "Today" and supplies timestamps (core SP-CORE-07).
package clock

import (
	"time"

	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/model"
)

// Clock supplies Today and timestamps. When Today is overridden, timestamps
// are that date at 00:00 local time so output is reproducible (CL-12).
type Clock struct {
	today      model.Date
	overridden bool
	now        func() time.Time
}

// New resolves Today: flag value, then env value, then the local date. An
// invalid override is a usage error naming the source.
func New(flagVal, envVal string, now func() time.Time) (*Clock, error) {
	if now == nil {
		now = time.Now
	}
	c := &Clock{now: now}
	src, val := "", ""
	switch {
	case flagVal != "":
		src, val = "--today", flagVal
	case envVal != "":
		src, val = "ACTIONTRACK_TODAY", envVal
	}
	if src != "" {
		d, ok := model.ParseDate(val)
		if !ok {
			return nil, errs.Invalidf("invalid date '%s' for %s; use YYYY-MM-DD", val, src)
		}
		c.today, c.overridden = d, true
		return c, nil
	}
	c.today = model.FromTime(now())
	return c, nil
}

// Today returns today's date.
func (c *Clock) Today() model.Date { return c.today }

// Now returns the timestamp to record, as an RFC 3339 string.
func (c *Clock) Now() string {
	if c.overridden {
		t := c.today.Time()
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local).Format(time.RFC3339)
	}
	return c.now().Format(time.RFC3339)
}
