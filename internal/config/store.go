// Package config manages the files shared by pbdash processes in one home.
package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jiseop121/pbdash/internal/alias"
)

const (
	dbFile      = "dbs.json"
	userFile    = "superusers.json"
	keyFile     = "superusers.key"
	contextFile = "context.json"
	pendingFile = "config.pending"
)

var (
	ErrBusy             = errors.New("configuration is busy")
	ErrRecoveryRequired = errors.New("configuration recovery required")
	ErrSetupConflict    = errors.New("setup conflicts with the existing configuration")
)

type Store struct {
	dir         string
	lockTimeout time.Duration
	rename      func(string, string) error
	readFile    func(string) ([]byte, error)
	encrypt     func([]byte, string) (string, error)
	decrypt     func([]byte, string) (string, error)
}

func NewStore(dir string) *Store {
	return &Store{
		dir: filepath.Clean(dir), lockTimeout: 5 * time.Second,
		rename: os.Rename, readFile: os.ReadFile,
		encrypt: encryptPassword, decrypt: decryptPassword,
	}
}

// These views share the home and locking policy used by multi-file operations.
func (s *Store) Databases() *DBStore       { return &DBStore{access{store: s}} }
func (s *Store) Accounts() *SuperuserStore { return &SuperuserStore{access{store: s}} }

// Tx is valid only in a View or Update callback. File contents are loaded
// lazily under the lock, with original bytes retained for exact rollback.
type Tx struct {
	DB      *DBStore
	SU      *SuperuserStore
	Context *ContextStore

	// Session is a working copy. Publish it only after Update succeeds.
	Session Context

	store    *Store
	missing  bool
	original map[string][]byte
	invalid  map[string]error
	changes  map[string][]byte

	dbs   []DB
	users []Superuser
	saved Context
	key   []byte
}

func (s *Store) View(ctx context.Context, fn func(*Tx) error) error {
	return s.run(ctx, false, fn)
}

func (s *Store) Update(ctx context.Context, fn func(*Tx) error) error {
	return s.run(ctx, true, fn)
}

func (s *Store) run(ctx context.Context, write bool, fn func(*Tx) error) error {
	lock, err := s.lock(ctx, write)
	if err != nil {
		return err
	}
	if lock != nil {
		defer lock.Close()
		if _, err := os.Lstat(filepath.Join(s.dir, pendingFile)); err == nil {
			return ErrRecoveryRequired
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	tx := &Tx{store: s, missing: lock == nil, original: make(map[string][]byte)}
	if write {
		tx.changes = make(map[string][]byte)
	}
	a := access{store: s, tx: tx}
	tx.DB = &DBStore{a}
	tx.SU = &SuperuserStore{a}
	tx.Context = &ContextStore{a}
	if err := fn(tx); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return tx.commit()
}

// A standalone store call is a single-operation transaction. Calls through
// tx.DB, tx.SU or tx.Context share the same lock and snapshot.
type access struct {
	store *Store
	tx    *Tx
}

func (a access) view(fn func(*Tx) error) error {
	if a.tx != nil {
		return fn(a.tx)
	}
	return a.store.View(context.Background(), fn)
}

func (a access) update(fn func(*Tx) error) error {
	if a.tx == nil {
		return a.store.Update(context.Background(), fn)
	}
	if a.tx.changes == nil {
		return errors.New("cannot modify a read-only transaction")
	}
	return fn(a.tx)
}

func (tx *Tx) read(name string, dst any) error {
	if _, ok := tx.original[name]; ok || tx.missing {
		// Explicit save and clear can repair malformed context JSON.
		if _, replaced := tx.changes[name]; dst == nil || replaced {
			return nil
		}
		return tx.invalid[name]
	}
	data, err := tx.store.readFile(filepath.Join(tx.store.dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tx.original[name] = data
	if dst == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	raw := bytes.TrimSpace(data)
	if name == contextFile && len(raw) == 0 {
		return nil
	}
	err = json.Unmarshal(raw, dst)
	if name == dbFile || name == userFile {
		if err != nil || bytes.Equal(raw, []byte("null")) || !tx.validEntries(name) {
			err = fmt.Errorf("%w: check %s", ErrRecoveryRequired, name)
		}
	}
	if err != nil {
		if tx.invalid == nil {
			tx.invalid = make(map[string]error)
		}
		tx.invalid[name] = fmt.Errorf("invalid %s: %w", name, err)
		return tx.invalid[name]
	}
	return nil
}

// Reject ambiguous aliases when decoding the snapshot, before selecting
// credentials or replacing a file. Metadata checks never require a key.
func (tx *Tx) validEntries(file string) bool {
	if file == dbFile {
		seen := make(map[string]bool, len(tx.dbs))
		for _, db := range tx.dbs {
			alias := alias.Key(db.Alias)
			if strings.TrimSpace(alias) == "" || seen[alias] || validateBaseURL(db.BaseURL) != nil {
				return false
			}
			seen[alias] = true
		}
		return true
	}
	seen := make(map[[2]string]bool, len(tx.users))
	for _, user := range tx.users {
		key := [2]string{alias.Key(user.DBAlias), alias.Key(user.Alias)}
		if strings.TrimSpace(key[0]) == "" || strings.TrimSpace(key[1]) == "" || seen[key] || (user.Password == "" && user.PasswordEnc == "") {
			return false
		}
		seen[key] = true
	}
	return true
}

// Changed reports whether a successful commit will replace or remove a file.
func (tx *Tx) Changed() bool { return len(tx.changes) != 0 }

func (tx *Tx) setChange(name string, data []byte) {
	prev := tx.original[name]
	// Deleting an empty file is different from leaving it in place.
	if (prev == nil) == (data == nil) && bytes.Equal(prev, data) {
		delete(tx.changes, name)
		return
	}
	tx.changes[name] = data
}

func (tx *Tx) saveJSON(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tx.setChange(name, append(data, '\n'))
	return nil
}

// ReservedPath keeps exports from replacing a live lock or configuration file.
// Compare directories by identity to cover paths through symlinked parents.
func (s *Store) ReservedPath(path string) bool {
	dir, name := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	for _, file := range []string{dbFile, userFile, contextFile, keyFile, pendingFile, "config.lock", "history"} {
		if !strings.EqualFold(name, file) {
			continue
		}
		// Keep symlink/.. intact, as the OS will resolve it during rename.
		home, homeErr := os.Stat(s.dir)
		dest, destErr := os.Stat(dir)
		if homeErr == nil && destErr == nil {
			return os.SameFile(home, dest)
		}
		a, _ := filepath.Abs(s.dir)
		b, _ := filepath.Abs(dir)
		return a == b
	}
	return false
}
