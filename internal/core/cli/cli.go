// Package cli is the command-line shell: root command, global flags, help,
// error printing and exit codes (core SP-CORE-20..28). Features register
// their own subcommands; core never imports them.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"actiontrack/internal/core/clock"
	"actiontrack/internal/core/config"
	"actiontrack/internal/core/errs"
	"actiontrack/internal/core/store"
)

// RunFunc executes a command with its positional arguments.
type RunFunc func(ctx *Ctx, args []string) error

// Command is a registered subcommand.
type Command struct {
	Name     string
	Summary  string
	Usage    string   // e.g. "list [--owner <name>] ..."
	Examples []string // at least one (NFR-08)
	// Build registers the command's own flags on fs and returns its runner.
	Build func(fs *flag.FlagSet) RunFunc
}

// Options configures one Execute call; all fields are optional.
type Options struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Now            func() time.Time
	TermWidth      func() int // 0 means "not a terminal"
}

// Ctx is passed to every command.
type Ctx struct {
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Clock          *clock.Clock
	StorePath      string
	Verbose        bool
	TermWidth      func() int

	configFlag string
	cfg        *config.Config
}

// Config loads the configuration on first use.
func (c *Ctx) Config() (*config.Config, error) {
	if c.cfg != nil {
		return c.cfg, nil
	}
	path, explicit := config.ResolvePath(c.configFlag, c.Getenv)
	cfg, err := config.Load(path, explicit)
	if err != nil {
		return nil, err
	}
	c.cfg = cfg
	return cfg, nil
}

// Warnf prints "warning: ..." to stderr.
func (c *Ctx) Warnf(format string, a ...any) {
	fmt.Fprintf(c.Stderr, "warning: "+format+"\n", a...)
}

// Infof prints "info: ..." to stderr.
func (c *Ctx) Infof(format string, a ...any) {
	fmt.Fprintf(c.Stderr, "info: "+format+"\n", a...)
}

// Notef prints "note: ..." to stderr.
func (c *Ctx) Notef(format string, a ...any) {
	fmt.Fprintf(c.Stderr, "note: "+format+"\n", a...)
}

// Tracef prints "trace: ..." to stderr, only with --verbose.
func (c *Ctx) Tracef(format string, a ...any) {
	if c.Verbose {
		fmt.Fprintf(c.Stderr, "trace: "+format+"\n", a...)
	}
}

// Printf writes to stdout.
func (c *Ctx) Printf(format string, a ...any) { fmt.Fprintf(c.Stdout, format, a...) }

// JSON writes exactly one JSON document to stdout (SP-CORE-25).
func (c *Ctx) JSON(v any) error { return WriteJSON(c.Stdout, v) }

// WriteJSON writes v as indented JSON followed by a newline.
func WriteJSON(w io.Writer, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return errs.Runtimef("cannot encode output: %v", err)
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// Root is the root command.
type Root struct {
	Name    string
	Version string
	cmds    map[string]*Command
}

// NewRoot creates the root command.
func NewRoot(name, version string) *Root {
	return &Root{Name: name, Version: version, cmds: map[string]*Command{}}
}

// Register adds subcommands.
func (r *Root) Register(cmds ...*Command) {
	for _, c := range cmds {
		r.cmds[c.Name] = c
	}
}

func (r *Root) names() []string {
	ns := make([]string, 0, len(r.cmds))
	for n := range r.cmds {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

var globalValueFlags = map[string]bool{"store": true, "config": true, "today": true}

func isGlobalFlag(name string) bool {
	return globalValueFlags[name] || name == "verbose" || name == "help" || name == "h" || name == "version"
}

// Execute runs the CLI with args (excluding the program name) and returns
// the process exit code.
func (r *Root) Execute(args []string, opt Options) (code int) {
	if opt.Stdout == nil {
		opt.Stdout = os.Stdout
	}
	if opt.Stderr == nil {
		opt.Stderr = os.Stderr
	}
	if opt.Getenv == nil {
		opt.Getenv = os.Getenv
	}
	verbose := false
	defer func() { // SP-CORE-26: no raw panic reaches the user
		if p := recover(); p != nil {
			fmt.Fprintf(opt.Stderr, "error: internal error: %v\n", p)
			if verbose {
				fmt.Fprintf(opt.Stderr, "%s", debug.Stack())
			}
			code = 1
		}
	}()

	// Find the subcommand: the first non-flag argument that is not the value
	// of a global flag. Leading globals are kept and parsed with the command.
	sub := -1
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || !strings.HasPrefix(a, "-") || a == "-" {
			sub = i
			break
		}
		name := strings.TrimLeft(a, "-")
		hasEq := strings.Contains(name, "=")
		if hasEq {
			name = name[:strings.Index(name, "=")]
		}
		switch {
		case name == "version":
			fmt.Fprintf(opt.Stdout, "%s %s\n", r.Name, r.Version)
			return 0
		case name == "help" || name == "h":
			r.rootHelp(opt.Stdout)
			return 0
		case name == "verbose":
		case globalValueFlags[name]:
			if !hasEq {
				i++
			}
		default:
			return r.fail(opt.Stderr, errs.Usagef("unknown flag %s", a), nil)
		}
	}
	if sub < 0 {
		return r.fail(opt.Stderr, errs.Usagef("no command given"), nil)
	}
	name := args[sub]
	if name == "help" {
		if sub+1 < len(args) {
			if c, ok := r.cmds[args[sub+1]]; ok {
				r.cmdHelp(opt.Stdout, c)
				return 0
			}
			return r.fail(opt.Stderr, errs.Usagef("unknown command '%s'", args[sub+1]), nil)
		}
		r.rootHelp(opt.Stdout)
		return 0
	}
	cmd, ok := r.cmds[name]
	if !ok {
		return r.fail(opt.Stderr, errs.Usagef("unknown command '%s'", name), nil)
	}

	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	run := cmd.Build(fs)
	own := map[string]bool{}
	fs.VisitAll(func(f *flag.Flag) { own[f.Name] = true })
	storeF := fs.String("store", "", "")
	configF := fs.String("config", "", "")
	todayF := fs.String("today", "", "")
	verboseF := fs.Bool("verbose", false, "")
	helpF := fs.Bool("help", false, "")
	fs.BoolVar(helpF, "h", false, "")

	rest := append(append([]string{}, args[:sub]...), args[sub+1:]...)
	var pos []string
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				r.cmdHelp(opt.Stdout, cmd)
				return 0
			}
			return r.fail(opt.Stderr, errs.Usagef("%s", flagMessage(err)), cmd)
		}
		rest = fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		rest = rest[1:]
	}
	verbose = *verboseF
	if *helpF {
		r.cmdHelp(opt.Stdout, cmd)
		return 0
	}

	clk, err := clock.New(*todayF, opt.Getenv("ACTIONTRACK_TODAY"), opt.Now)
	if err != nil {
		return r.fail(opt.Stderr, err, cmd)
	}
	tw := opt.TermWidth
	if tw == nil {
		tw = func() int { return terminalWidth(opt.Stdout) }
	}
	ctx := &Ctx{
		Stdout: opt.Stdout, Stderr: opt.Stderr, Getenv: opt.Getenv, Clock: clk,
		StorePath: store.ResolvePath(*storeF, opt.Getenv), Verbose: verbose,
		TermWidth: tw, configFlag: *configF,
	}
	if err := run(ctx, pos); err != nil {
		return r.fail(opt.Stderr, err, cmd)
	}
	return 0
}

func flagMessage(err error) string {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "flag provided but not defined: "):
		return "unknown flag --" + strings.TrimLeft(strings.TrimPrefix(msg, "flag provided but not defined: "), "-")
	case strings.HasPrefix(msg, "flag needs an argument: "):
		return "flag --" + strings.TrimLeft(strings.TrimPrefix(msg, "flag needs an argument: "), "-") + " needs a value"
	}
	return msg
}

// fail prints an error and returns its exit code.
func (r *Root) fail(w io.Writer, err error, cmd *Command) int {
	var e *errs.Error
	if errors.As(err, &e) {
		if e.Msg != "" {
			fmt.Fprintf(w, "error: %s\n", e.Msg)
		}
		if e.ShowUsage {
			if cmd != nil {
				fmt.Fprintf(w, "\nUsage: %s %s\n(run '%s help %s' for details)\n", r.Name, cmd.Usage, r.Name, cmd.Name)
			} else {
				r.rootUsage(w)
			}
		}
		return int(e.Kind)
	}
	fmt.Fprintf(w, "error: %v\n", err)
	return 1
}

const globalFlagHelp = `Global flags:
  --store <path>    store file (env ACTIONTRACK_STORE)
  --config <path>   config file (env ACTIONTRACK_CONFIG)
  --today <date>    treat this date (YYYY-MM-DD) as today (env ACTIONTRACK_TODAY)
  --verbose         print diagnostic trace output to stderr
  --help            show help
  --version         show the version`

func (r *Root) rootUsage(w io.Writer) {
	fmt.Fprintf(w, "\nUsage: %s [global flags] <command> [arguments]\nCommands: %s\n(run '%s --help' for details)\n",
		r.Name, strings.Join(r.names(), ", "), r.Name)
}

func (r *Root) rootHelp(w io.Writer) {
	fmt.Fprintf(w, "%s: extract, track and follow up on action items from meeting notes.\n\nUsage: %s [global flags] <command> [arguments]\n\nCommands:\n", r.Name, r.Name)
	for _, n := range r.names() {
		fmt.Fprintf(w, "  %-9s %s\n", n, r.cmds[n].Summary)
	}
	fmt.Fprintf(w, "\n%s\n\nExamples:\n  %s ingest ./notes\n  %s list --status overdue\n  %s help followup\n", globalFlagHelp, r.Name, r.Name, r.Name)
}

func (r *Root) cmdHelp(w io.Writer, c *Command) {
	fmt.Fprintf(w, "%s\n\nUsage: %s %s\n", c.Summary, r.Name, c.Usage)
	fs := flag.NewFlagSet(c.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.Build(fs)
	var lines []string
	fs.VisitAll(func(f *flag.Flag) {
		name := "--" + f.Name
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); !isBool {
			name += " <value>"
		}
		lines = append(lines, fmt.Sprintf("  %-22s %s", name, f.Usage))
	})
	if len(lines) > 0 {
		fmt.Fprintf(w, "\nFlags:\n%s\n", strings.Join(lines, "\n"))
	}
	fmt.Fprintf(w, "\n%s\n\nExamples:\n", globalFlagHelp)
	for _, e := range c.Examples {
		fmt.Fprintf(w, "  %s\n", e)
	}
}
