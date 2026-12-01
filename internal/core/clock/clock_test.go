package clock

import (
	"testing"
	"time"
)

func fixed(s string) func() time.Time {
	return func() time.Time { t, _ := time.ParseInLocation("2006-01-02 15:04", s, time.Local); return t }
}

func TestPrecedence(t *testing.T) { // TC-CORE-09..11
	c, err := New("2026-10-15", "2026-01-01", fixed("2026-12-01 23:30"))
	if err != nil || c.Today() != "2026-10-15" {
		t.Fatalf("flag should win: %v %v", c, err)
	}
	c, _ = New("", "2026-09-20", fixed("2026-12-01 23:30"))
	if c.Today() != "2026-09-20" {
		t.Error("env should be used")
	}
	c, _ = New("", "", fixed("2026-12-01 23:30"))
	if c.Today() != "2026-12-01" {
		t.Errorf("default is the local date, got %s", c.Today())
	}
}

func TestInvalidToday(t *testing.T) { // TC-CORE-12
	for _, v := range []string{"15/10/2026", "today", "2026-02-30"} {
		if _, err := New(v, "", nil); err == nil {
			t.Errorf("%q should be rejected", v)
		}
	}
	if _, err := New("", "nonsense", nil); err == nil {
		t.Error("bad env should be rejected")
	}
}

func TestTimestampsDeterministicWhenOverridden(t *testing.T) { // CL-12
	a, _ := New("2026-10-15", "", fixed("2026-12-01 10:00"))
	b, _ := New("2026-10-15", "", fixed("2027-05-05 18:00"))
	if a.Now() != b.Now() {
		t.Errorf("timestamps must not depend on wall clock: %s vs %s", a.Now(), b.Now())
	}
}
