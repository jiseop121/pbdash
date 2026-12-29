//go:build unix

package config

import (
	"os"

	"golang.org/x/sys/unix"
)

func tryLock(f *os.File, write bool) (bool, error) {
	mode := unix.LOCK_SH
	if write {
		mode = unix.LOCK_EX
	}
	err := unix.Flock(int(f.Fd()), mode|unix.LOCK_NB)
	if err == unix.EWOULDBLOCK || err == unix.EINTR {
		return false, nil
	}
	return err == nil, err
}
