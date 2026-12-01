// Package app assembles the root command from the core shell and the feature
// modules. Features depend only on core; this is the only place that knows
// all of them.
package app

import (
	"actiontrack/internal/core/cli"
	"actiontrack/internal/done"
	"actiontrack/internal/followup"
	"actiontrack/internal/ingest"
	"actiontrack/internal/list"
)

// Version is overridden at build time with -ldflags.
var Version = "0.1.0"

// Root returns the fully assembled root command.
func Root() *cli.Root {
	r := cli.NewRoot("actiontrack", Version)
	r.Register(ingest.Command(), list.Command(), done.DoneCommand(), done.AssignCommand(), followup.Command())
	// further feature modules are registered here as they are implemented
	return r
}
