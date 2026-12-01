package store

import (
	"os"
	"path/filepath"
	"time"

	"actiontrack/internal/core/errs"
)

// LockWait is how long a writer waits for the lock (CL-04: 5 seconds).
var LockWait = 5 * time.Second

// Lock takes the exclusive writer lock on <store>.lock and returns a release
// function. Readers (list, followup) never lock (SP-CORE-17). The store
// directory is created if needed.
func Lock(path string) (release func(), err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, errs.Runtimef("cannot create store directory '%s': %v", dir, err)
	}
	lockPath := path + ".lock"
	deadline := time.Now().Add(LockWait)
	for {
		rel, ok, lerr := tryLock(lockPath)
		if lerr != nil {
			return nil, errs.Runtimef("cannot lock store '%s': %v", path, lerr)
		}
		if ok {
			return rel, nil
		}
		if time.Now().After(deadline) {
			return nil, errs.Runtimef("store is locked by another actiontrack process (lock file '%s'); try again shortly", lockPath)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
