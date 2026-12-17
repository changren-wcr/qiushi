//go:build unix

package main

import (
	"os"
	"syscall"
)

// Keep the existing whole-file lock. Contention and interrupted syscalls
// return control to the caller so cancellation remains responsive.
func tryIssueLock(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == syscall.EWOULDBLOCK || err == syscall.EINTR {
		return false, nil
	}
	return err == nil, err
}
