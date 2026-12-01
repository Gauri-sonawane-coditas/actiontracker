// Package errs defines the error categories shared by all modules and their
// process exit codes (core spec SP-CORE-23).
package errs

import (
	"errors"
	"fmt"
)

// Kind is an error category.
type Kind int

const (
	Runtime   Kind = 1 // I/O, store, persistence, lock
	Usage     Kind = 2 // usage / validation
	NotFound  Kind = 3 // unknown ID, unknown person
	Ambiguous Kind = 4 // ambiguous input
)

// Error is a categorised error. Msg is the text printed after "error: ".
type Error struct {
	Kind      Kind
	Msg       string
	ShowUsage bool // print the subcommand usage after the message (usage errors)
}

// Silent returns an error that only sets the exit code: the command has
// already reported every problem itself (e.g. one line per ID).
func Silent(k Kind) *Error { return &Error{Kind: k} }

func (e *Error) Error() string { return e.Msg }

func newf(k Kind, usage bool, format string, a ...any) *Error {
	return &Error{Kind: k, Msg: fmt.Sprintf(format, a...), ShowUsage: usage}
}

// Usagef returns a usage error (exit 2) that prints the command usage.
func Usagef(format string, a ...any) *Error { return newf(Usage, true, format, a...) }

// Invalidf returns a validation error (exit 2) without usage text.
func Invalidf(format string, a ...any) *Error { return newf(Usage, false, format, a...) }

// Runtimef returns a runtime error (exit 1).
func Runtimef(format string, a ...any) *Error { return newf(Runtime, false, format, a...) }

// NotFoundf returns a not-found error (exit 3).
func NotFoundf(format string, a ...any) *Error { return newf(NotFound, false, format, a...) }

// Ambiguousf returns an ambiguous-input error (exit 4).
func Ambiguousf(format string, a ...any) *Error { return newf(Ambiguous, false, format, a...) }

// ExitCode maps an error to a process exit code. nil maps to 0; an
// uncategorised error maps to 1.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var e *Error
	if errors.As(err, &e) {
		return int(e.Kind)
	}
	return 1
}
