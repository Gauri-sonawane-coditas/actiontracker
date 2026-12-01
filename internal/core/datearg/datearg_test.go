package datearg

import "testing"

func TestParse(t *testing.T) { // TC-CORE-13..17
	today := "2026-10-15"
	ok := map[string]string{"2026-09-05": "2026-09-05", "today": "2026-10-15", "TOMORROW": "2026-10-16", " tomorrow ": "2026-10-16"}
	for in, want := range ok {
		got, err := Parse("--due-before", in, "2026-10-15")
		if err != nil || string(got) != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"2026-02-30", "2026-13-01", "next week", "Friday", "", "2026-9-5"} {
		if _, err := Parse("--due-before", in, "2026-10-15"); err == nil {
			t.Errorf("Parse(%q) should fail", in)
		}
	}
	_ = today
}
