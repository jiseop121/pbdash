package config

import (
	"fmt"
	"hash/maphash"
	"slices"
	"sort"
	"strings"

	"github.com/jiseop121/pbdash/internal/alias"
)

type Superuser struct {
	DBAlias     string `json:"dbAlias"`
	Alias       string `json:"alias"`
	Email       string `json:"email"`
	Password    string `json:"password,omitempty"`
	PasswordEnc string `json:"passwordEnc,omitempty"`
}

func (u Superuser) metadata() Superuser {
	return Superuser{DBAlias: u.DBAlias, Alias: u.Alias, Email: u.Email}
}

type SuperuserStore struct{ access }

func NewSuperuserStore(dir string) *SuperuserStore {
	return &SuperuserStore{access{store: NewStore(dir)}}
}

func (s *SuperuserStore) ListByDB(dbAlias string) ([]Superuser, error) {
	return s.list(dbAlias, true)
}

func (s *SuperuserStore) List() ([]Superuser, error) {
	return s.list("", false)
}

func (s *SuperuserStore) list(dbAlias string, filter bool) ([]Superuser, error) {
	var items []Superuser
	err := s.view(func(tx *Tx) error {
		if err := tx.read(userFile, &tx.users); err != nil {
			return err
		}
		items = make([]Superuser, 0, len(tx.users))
		for _, it := range tx.users {
			if !filter || strings.EqualFold(dbAlias, it.DBAlias) {
				items = append(items, it.metadata())
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		left, right := items[i], items[j]
		if filter {
			return strings.ToLower(left.Alias) < strings.ToLower(right.Alias)
		}
		return strings.ToLower(left.DBAlias+"/"+left.Alias) < strings.ToLower(right.DBAlias+"/"+right.Alias)
	})
	return items, nil
}

func (tx *Tx) lookup(db, alias string) (Superuser, bool, error) {
	if err := tx.read(userFile, &tx.users); err != nil {
		return Superuser{}, false, err
	}
	for _, it := range tx.users {
		if strings.EqualFold(db, it.DBAlias) && strings.EqualFold(alias, it.Alias) {
			return it, true, nil
		}
	}
	return Superuser{}, false, nil
}

func (s *SuperuserStore) Metadata(db, alias string) (user Superuser, found bool, err error) {
	err = s.view(func(tx *Tx) error {
		it, ok, err := tx.lookup(db, alias)
		user, found = it.metadata(), ok
		return err
	})
	return user, found, err
}

// Legacy plaintext and encrypted credentials both need a comparable, process-
// local revision for token invalidation. Never expose the plaintext in metadata.
var revisionSeed = maphash.MakeSeed()

// Credential captures the key and only the selected account. Authentication can
// happen after unlocking and a cached token never needs to open the ciphertext.
func (tx *Tx) Credential(db, alias string) (Superuser, func() (string, error), bool, error) {
	it, ok, err := tx.lookup(db, alias)
	if err != nil || !ok {
		return Superuser{}, nil, false, err
	}
	meta := it.metadata()
	if it.PasswordEnc == "" {
		plain := it.Password
		meta.PasswordEnc = fmt.Sprintf("legacy:%x", maphash.String(revisionSeed, plain))
		return meta, func() (string, error) { return plain, nil }, true, nil
	}
	key, err := tx.loadKey(false)
	if err != nil {
		return Superuser{}, nil, false, err
	}
	enc := it.PasswordEnc
	// Invalidate a cached token if the key file changes as well.
	meta.PasswordEnc = fmt.Sprintf("%x:%s", maphash.Bytes(revisionSeed, key), enc)
	decrypt := tx.store.decrypt
	return meta, func() (string, error) { return decrypt(key, enc) }, true, nil
}

func (s *SuperuserStore) Find(db, alias string) (user Superuser, found bool, err error) {
	err = s.view(func(tx *Tx) error {
		meta, read, ok, err := tx.Credential(db, alias)
		if err != nil || !ok {
			return err
		}
		meta.Password, err = read()
		if err != nil {
			return err
		}
		user, found = meta, true
		return nil
	})
	return user, found, err
}

// Validate every original ciphertext, including ones being replaced or removed.
// Keep existing ciphertext intact and encrypt only new or legacy plaintext.
func (tx *Tx) saveUsers(next []Superuser) error {
	hasEncrypted := slices.ContainsFunc(tx.users, func(it Superuser) bool { return it.PasswordEnc != "" })
	if hasEncrypted || len(next) > 0 {
		key, err := tx.loadKey(!hasEncrypted)
		if err != nil {
			return err
		}
		for i, it := range tx.users {
			if it.PasswordEnc == "" {
				continue
			}
			plain, err := tx.store.decrypt(key, it.PasswordEnc)
			if err != nil {
				return fmt.Errorf("decrypt superuser password: %w", err)
			}
			// An in-place edit retains order. Reuse ciphertext when the
			// supplied password matches, without another decryption.
			if len(next) == len(tx.users) && next[i].Password != "" && next[i].Password == plain {
				next[i].PasswordEnc = it.PasswordEnc
			}
		}
		for i := range next {
			if next[i].PasswordEnc == "" {
				encrypted, err := tx.store.encrypt(key, next[i].Password)
				if err != nil {
					return err
				}
				next[i].PasswordEnc = encrypted
			}
			next[i].Password = ""
		}
	}
	if slices.Equal(tx.users, next) {
		return nil
	}
	tx.users = next
	return tx.saveJSON(userFile, next)
}

func (s *SuperuserStore) Add(dbAlias, alias, email, password string) error {
	_, err := s.AddReturning(dbAlias, alias, email, password)
	return err
}

func (s *SuperuserStore) AddReturning(dbAlias, alias, email, password string) (Superuser, error) {
	if strings.TrimSpace(dbAlias) == "" || strings.TrimSpace(alias) == "" || strings.TrimSpace(email) == "" || password == "" {
		return Superuser{}, NewValidationError("--db, --alias, --email, and --password are required")
	}
	user := Superuser{DBAlias: dbAlias, Alias: alias, Email: email, Password: password}
	err := s.update(func(tx *Tx) error {
		if _, found, err := tx.lookup(dbAlias, alias); err != nil {
			return err
		} else if found {
			return duplicateUser(dbAlias, alias)
		}
		return tx.saveUsers(append(slices.Clone(tx.users), user))
	})
	if err != nil {
		return Superuser{}, err
	}
	return user.metadata(), nil
}

func (s *SuperuserStore) Update(dbAlias, currentAlias, nextAlias, email, password string) error {
	_, err := s.UpdateReturning(dbAlias, currentAlias, nextAlias, email, password)
	return err
}

func (s *SuperuserStore) UpdateReturning(dbAlias, currentAlias, nextAlias, email, password string) (Superuser, error) {
	if strings.TrimSpace(dbAlias) == "" || strings.TrimSpace(currentAlias) == "" || strings.TrimSpace(nextAlias) == "" || strings.TrimSpace(email) == "" {
		return Superuser{}, NewValidationError("--db, current alias, alias, and --email are required")
	}
	user := Superuser{DBAlias: dbAlias, Alias: nextAlias, Email: email, Password: password}
	err := s.update(func(tx *Tx) error {
		if err := tx.read(userFile, &tx.users); err != nil {
			return err
		}
		target := -1
		for i, it := range tx.users {
			if !strings.EqualFold(it.DBAlias, dbAlias) {
				continue
			}
			if strings.EqualFold(it.Alias, currentAlias) {
				target = i
				continue
			}
			if strings.EqualFold(it.Alias, nextAlias) {
				return duplicateUser(dbAlias, nextAlias)
			}
		}
		if target < 0 {
			return missingUser(dbAlias, currentAlias)
		}
		next := slices.Clone(tx.users)
		user.DBAlias = next[target].DBAlias
		if password == "" {
			user.Password, user.PasswordEnc = next[target].Password, next[target].PasswordEnc
		}
		next[target] = user
		return tx.saveUsers(next)
	})
	if err != nil {
		return Superuser{}, err
	}
	return user.metadata(), nil
}

func (s *SuperuserStore) Remove(dbAlias, alias string) error {
	return s.remove(dbAlias, alias, false)
}

func (s *SuperuserStore) RemoveByDB(dbAlias string) error {
	return s.remove(dbAlias, "", true)
}

func (s *SuperuserStore) remove(dbAlias, alias string, all bool) error {
	return s.update(func(tx *Tx) error {
		if err := tx.read(userFile, &tx.users); err != nil {
			return err
		}
		next := slices.DeleteFunc(slices.Clone(tx.users), func(it Superuser) bool {
			return strings.EqualFold(it.DBAlias, dbAlias) && (all || strings.EqualFold(it.Alias, alias))
		})
		if len(next) == len(tx.users) {
			if all {
				return nil
			}
			return missingUser(dbAlias, alias)
		}
		return tx.saveUsers(next)
	})
}

func (s *SuperuserStore) ReassignDBAlias(currentAlias, nextAlias string) error {
	if strings.TrimSpace(currentAlias) == "" || strings.TrimSpace(nextAlias) == "" {
		return NewValidationError("current db alias and next db alias are required")
	}
	return s.update(func(tx *Tx) error {
		if err := tx.read(userFile, &tx.users); err != nil {
			return err
		}
		next := slices.Clone(tx.users)
		seen := map[string]bool{}
		changed := false
		for i, it := range next {
			if strings.EqualFold(it.DBAlias, currentAlias) {
				next[i].DBAlias = nextAlias
				changed = true
			}
			if strings.EqualFold(next[i].DBAlias, nextAlias) {
				key := alias.Key(it.Alias)
				if seen[key] {
					return duplicateUser(nextAlias, it.Alias)
				}
				seen[key] = true
			}
		}
		if !changed {
			return nil
		}
		return tx.saveUsers(next)
	})
}

func duplicateUser(dbAlias, alias string) error {
	return NewValidationError(fmt.Sprintf("superuser alias %q already exists for db %q", alias, dbAlias))
}

func missingUser(dbAlias, alias string) error {
	return NewValidationError(fmt.Sprintf("superuser alias %q is not configured for db %q", alias, dbAlias))
}
