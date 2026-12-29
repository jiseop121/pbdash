package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A nil payload denotes deletion. Replacements use unique files on the same
// filesystem, so neither a partial write nor a predictable temp path is visible.
func (s *Store) stage(name string, data []byte) (string, error) {
	if data == nil {
		return "", nil
	}
	f, err := os.CreateTemp(s.dir, "."+name+".*")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (s *Store) replace(name, tmp string) error {
	dst := filepath.Join(s.dir, name)
	if tmp == "" {
		return os.Remove(dst)
	}
	return s.rename(tmp, dst)
}

func (tx *Tx) commit() error {
	if len(tx.changes) == 0 {
		return nil
	}
	s := tx.store
	var names []string
	staged := map[string]string{}
	for name, data := range tx.changes {
		if prev := tx.original[name]; bytes.Equal(prev, data) && (prev == nil) == (data == nil) {
			continue
		}
		tmp, err := s.stage(name, data)
		if err != nil {
			return err
		}
		if tmp != "" {
			defer os.Remove(tmp)
		}
		staged[name] = tmp
		names = append(names, name)
	}
	slices.Sort(names)
	marker := filepath.Join(s.dir, pendingFile)
	if len(names) > 1 {
		data, err := json.Marshal(names)
		if err != nil {
			return err
		}
		tmp, err := s.stage(pendingFile, data)
		if err != nil {
			return err
		}
		defer os.Remove(tmp)
		if err := s.replace(pendingFile, tmp); err != nil {
			return err
		}
	}
	for i, name := range names {
		if err := s.replace(name, staged[name]); err != nil {
			if len(names) == 1 {
				return err
			}
			return tx.rollback(names[:i], err)
		}
	}
	if len(names) > 1 {
		if err := os.Remove(marker); err != nil {
			return tx.rollback(names, err)
		}
	}
	return nil
}

func (tx *Tx) rollback(replaced []string, cause error) error {
	s := tx.store
	var failed []string
	for _, name := range slices.Backward(replaced) {
		tmp, err := s.stage(name, tx.original[name])
		if err == nil {
			err = s.replace(name, tmp)
			if tmp != "" && err != nil {
				os.Remove(tmp)
			}
		}
		if err != nil {
			failed = append(failed, name)
		}
	}
	if len(failed) == 0 {
		if err := os.Remove(filepath.Join(s.dir, pendingFile)); err == nil {
			return cause
		}
		failed = append(failed, pendingFile)
	}
	return fmt.Errorf("%w: %s", ErrRecoveryRequired, strings.Join(failed, ", "))
}
