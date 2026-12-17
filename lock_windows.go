package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// Windows byte-range locks can extend past EOF. Every client locks byte zero
// of the same empty issue file, and closing its handle releases that lock.
func tryIssueLock(file *os.File) (bool, error) {
	flags := windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	err := windows.LockFileEx(windows.Handle(file.Fd()), uint32(flags), 0, 1, 0, &windows.Overlapped{})
	if err == windows.ERROR_LOCK_VIOLATION {
		return false, nil
	}
	return err == nil, err
}
