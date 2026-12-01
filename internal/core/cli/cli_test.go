package cli

import (
	"bytes"
	"flag"
	"strings"
	"testing"
	"time"

	"actiontrack/internal/core/errs"
)

func newRoot() *Root {
	r := NewRoot("actiontrack", "test")
	r.Register(&Command{
		Name: "echo", Summary: "echo stub", Usage: "echo [--loud] <word>",
		Examples: []string{"actiontrack echo hi"},
		Build: func(fs *flag.FlagSet) RunFunc {
			loud := fs.Bool("loud", false, "shout")
			return func(c *Ctx, args []string) error {
				if len(args) != 1 {
					return errs.Usagef("expected exactly one word")
				}
				c.Warnf("careful")
				c.Printf("today=%s store=%s loud=%v arg=%s\n", c.Clock.Today(), c.StorePath, *loud, args[0])
				return nil
			}
		},
	}, &Command{
		Name: "fail", Summary: "error stub", Usage: "fail <kind>",
		Examples: []string{"actiontrack fail notfound"},
		Build: func(fs *flag.FlagSet) RunFunc {
			return func(c *Ctx, args []string) error {
				switch args[0] {
				case "runtime":
					return errs.Runtimef("disk on fire: %s", "/x")
				case "usage":
					return errs.Usagef("bad input")
				case "notfound":
					return errs.NotFoundf("no action item with ID %s. Run 'actiontrack list' to see IDs.", "42")
				case "ambiguous":
					return errs.Ambiguousf("ambiguous")
				case "panic":
					panic("boom")
				}
				return nil
			}
		},
	})
	return r
}

func run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := newRoot().Execute(args, Options{
		Stdout: &out, Stderr: &errb,
		Getenv: func(string) string { return "" },
		Now:    func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) },
	})
	return code, out.String(), errb.String()
}

func TestHelpAndVersion(t *testing.T) { // TC-CORE-53, 54, 56
	code, out, _ := run(t, "--help")
	if code != 0 || !strings.Contains(out, "echo") || !strings.Contains(out, "fail") {
		t.Errorf("root help: %d %q", code, out)
	}
	code, out, _ = run(t, "--version")
	if code != 0 || !strings.Contains(out, "test") {
		t.Errorf("version: %d %q", code, out)
	}
	code, out, _ = run(t, "help", "echo")
	if code != 0 || !strings.Contains(out, "Usage:") || !strings.Contains(out, "--loud") || !strings.Contains(out, "Examples:") {
		t.Errorf("command help: %d %q", code, out)
	}
	code, out, _ = run(t, "echo", "--help")
	if code != 0 || !strings.Contains(out, "Examples:") {
		t.Errorf("--help after command: %d %q", code, out)
	}
}

func TestGlobalFlagsEitherPosition(t *testing.T) { // TC-CORE-55
	_, a, _ := run(t, "--today", "2026-10-15", "--store", "/s.json", "echo", "x")
	_, b, _ := run(t, "echo", "x", "--today", "2026-10-15", "--store=/s.json")
	_, c, _ := run(t, "echo", "--today=2026-10-15", "x", "--store", "/s.json")
	if a != b || b != c || !strings.Contains(a, "today=2026-10-15 store=/s.json") {
		t.Errorf("differs:\n%s\n%s\n%s", a, b, c)
	}
}

func TestDefaultTodayIsLocalDate(t *testing.T) { // TC-CORE-11
	_, out, _ := run(t, "echo", "x")
	if !strings.Contains(out, "today=2026-12-01") {
		t.Error(out)
	}
}

func TestUsageErrors(t *testing.T) { // TC-CORE-12, 57..59
	cases := [][]string{
		{},                                     // no command
		{"frobnicate"},                         // unknown command
		{"echo", "--colour", "x"},              // unknown flag
		{"--bogus", "echo", "x"},               // unknown global flag
		{"echo"},                               // missing argument (command-level)
		{"echo", "a", "b"},                     // extra argument
		{"echo", "x", "--today", "15/10/2026"}, // invalid value
		{"echo", "x", "--today"},               // missing flag value
	}
	for _, args := range cases {
		code, out, e := run(t, args...)
		if code != 2 || out != "" || !strings.HasPrefix(e, "error:") {
			t.Errorf("%v: code=%d out=%q err=%q", args, code, out, e)
		}
	}
	_, _, e := run(t, "frobnicate")
	if !strings.Contains(e, "unknown command 'frobnicate'") || !strings.Contains(e, "Usage:") {
		t.Errorf("message/usage: %q", e)
	}
	_, _, e = run(t, "echo", "--colour", "x")
	if !strings.Contains(e, "unknown flag --colour") || !strings.Contains(e, "Usage: actiontrack echo") {
		t.Errorf("flag message: %q", e)
	}
}

func TestStreams(t *testing.T) { // TC-CORE-60
	_, out, e := run(t, "echo", "x")
	if strings.Contains(out, "warning:") || !strings.Contains(e, "warning: careful") {
		t.Errorf("warnings belong on stderr only: out=%q err=%q", out, e)
	}
}

func TestExitCodeMapping(t *testing.T) { // TC-CORE-61, 62
	want := map[string]int{"runtime": 1, "usage": 2, "notfound": 3, "ambiguous": 4}
	for k, w := range want {
		code, _, e := run(t, "fail", k)
		if code != w {
			t.Errorf("%s: code %d want %d (%s)", k, code, w, e)
		}
	}
	_, _, e := run(t, "fail", "notfound")
	if !strings.Contains(e, "42") || !strings.Contains(e, "actiontrack list") {
		t.Errorf("message should name the input and a next step: %q", e)
	}
}

func TestPanicRecovered(t *testing.T) { // TC-CORE-64, 65
	code, _, e := run(t, "fail", "panic")
	if code != 1 || !strings.Contains(e, "error: internal error: boom") || strings.Contains(e, "goroutine") {
		t.Errorf("plain: %d %q", code, e)
	}
	code, _, e = run(t, "fail", "panic", "--verbose")
	if code != 1 || !strings.Contains(e, "goroutine") {
		t.Errorf("verbose should add a stack trace: %d %q", code, e)
	}
}

func TestWriteJSONConventions(t *testing.T) { // TC-CORE-63
	var b bytes.Buffer
	type v struct {
		B string  `json:"b_key"`
		A *string `json:"a_key"`
	}
	WriteJSON(&b, v{B: "x"})
	if b.String() != "{\n  \"b_key\": \"x\",\n  \"a_key\": null\n}\n" {
		t.Errorf("%q", b.String())
	}
}
