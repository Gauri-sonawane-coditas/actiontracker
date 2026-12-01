// Package model holds the domain types shared by every module (core spec
// SP-CORE-01..06): items, occurrences, owners, flags, dates and status.
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// Date is a calendar date (no time) written "YYYY-MM-DD". The zero value ""
// means "no date". Because the format is fixed-width, string order equals
// chronological order.
type Date string

// ParseDate parses a strict, zero-padded YYYY-MM-DD calendar date.
func ParseDate(s string) (Date, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return "", false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return "", false
	}
	return Date(s), true
}

// MakeDate builds a Date; ok is false for impossible dates such as 2026-02-30.
func MakeDate(y int, m time.Month, d int) (Date, bool) {
	t := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if t.Year() != y || t.Month() != m || t.Day() != d {
		return "", false
	}
	return Date(t.Format("2006-01-02")), true
}

// FromTime returns the calendar date of t (in t's own location).
func FromTime(t time.Time) Date { return Date(t.Format("2006-01-02")) }

// Empty reports whether the date is unset.
func (d Date) Empty() bool { return d == "" }

func (d Date) String() string { return string(d) }

// Time returns the date as midnight UTC. It panics on an invalid non-empty date.
func (d Date) Time() time.Time {
	t, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		panic(fmt.Sprintf("model: invalid date %q", string(d)))
	}
	return t
}

// AddDays returns the date n days later (n may be negative).
func (d Date) AddDays(n int) Date { return FromTime(d.Time().AddDate(0, 0, n)) }

// Weekday returns the day of week.
func (d Date) Weekday() time.Weekday { return d.Time().Weekday() }

// DaysSince returns the whole number of days from o to d.
func (d Date) DaysSince(o Date) int {
	return int(d.Time().Sub(o.Time()).Hours() / 24)
}

// Before reports whether d is strictly earlier than o. Both must be set.
func (d Date) Before(o Date) bool { return d < o }

// MarshalJSON writes null for an unset date.
func (d Date) MarshalJSON() ([]byte, error) {
	if d == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(d))
}

// UnmarshalJSON accepts null or a strict YYYY-MM-DD string.
func (d *Date) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*d = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "" {
		*d = ""
		return nil
	}
	v, ok := ParseDate(s)
	if !ok {
		return fmt.Errorf("invalid date %q", s)
	}
	*d = v
	return nil
}
