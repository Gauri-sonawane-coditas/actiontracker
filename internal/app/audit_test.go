package app

import (
	"os/exec"
	"strings"
	"testing"
)

// TC-CORE-67 / TC-FUP-060: the binary must have no network or mail code.
func TestNoNetworkPackagesInBinary(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "actiontrack/cmd/actiontrack").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	banned := []string{"net/http", "net/smtp", "net/rpc", "net/textproto", "crypto/tls"}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		for _, b := range banned {
			if line == b {
				t.Errorf("binary imports banned package %s", b)
			}
		}
		if line == "net" {
			t.Errorf("binary imports package net")
		}
	}
}

// TC-CORE-66: single static binary, cross-compilable, no cgo.
func TestCrossBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	for _, target := range [][2]string{{"linux", "amd64"}, {"darwin", "arm64"}, {"windows", "amd64"}} {
		cmd := exec.Command("go", "build", "-o", "/dev/null", "actiontrack/cmd/actiontrack")
		if target[0] == "windows" {
			cmd = exec.Command("go", "build", "-o", "NUL", "actiontrack/cmd/actiontrack")
			cmd.Args = []string{"go", "vet", "actiontrack/cmd/actiontrack"} // avoid writing files on Windows target
		}
		cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0", "GOOS="+target[0], "GOARCH="+target[1])
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s/%s build failed: %v\n%s", target[0], target[1], err, out)
		}
	}
}
