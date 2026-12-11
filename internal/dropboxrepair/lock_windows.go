//go:build windows

package dropboxrepair

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// lockBackup takes an exclusive lock on the backup's operator file. Windows has
// no flock, so this locks one byte of the same file with LockFileEx. Closing the
// handle releases the lock, even after a process crash, as closing the file does
// on Unix.
func lockBackup(backup string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(backup, ".operator.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	overlapped := new(windows.Overlapped)
	err = windows.LockFileEx(windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped)
	if err != nil {
		f.Close()
		return nil, errors.New("another repair operator holds this backup")
	}
	return func() { f.Close() }, nil
}
