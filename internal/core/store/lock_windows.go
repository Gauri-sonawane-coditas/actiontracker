//go:build windows

package store

import (
	"errors"
	"os"
)

// tryLock uses exclusive creation of the lock file. Unlike flock, a crash can
// leave the file behind; the error message names it so it can be removed.
func tryLock(lockPath string) (func(), bool, error) {
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() {
		f.Close()
		os.Remove(lockPath)
	}, true, nil
}
