package config

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// The lock file is never replaced or unlinked. Closing it releases the lock,
// even if a process exits between two file replacements.
func (s *Store) lock(ctx context.Context, write bool) (*os.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := filepath.Join(s.dir, "config.lock")
	var f *os.File
	var err error
	if write {
		if err := os.MkdirAll(s.dir, 0700); err != nil {
			return nil, err
		}
	} else {
		f, err = os.Open(path)
	}
	if write || errors.Is(err, os.ErrNotExist) {
		f, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if !write && errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, err
	}
	var deadline *time.Timer
	var retry *time.Ticker
	for {
		ok, err := tryLock(f, write)
		if err != nil {
			f.Close()
			return nil, err
		}
		if ok {
			return f, nil
		}
		if deadline == nil {
			deadline = time.NewTimer(s.lockTimeout)
			defer deadline.Stop()
			retry = time.NewTicker(10 * time.Millisecond)
			defer retry.Stop()
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, ctx.Err()
		case <-deadline.C:
			f.Close()
			return nil, ErrBusy
		case <-retry.C:
		}
	}
}
