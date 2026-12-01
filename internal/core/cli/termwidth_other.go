//go:build !linux && !darwin

package cli

import "io"

func terminalWidth(w io.Writer) int { return 0 }
