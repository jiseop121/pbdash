package config

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type DB struct {
	Alias   string `json:"alias"`
	BaseURL string `json:"baseUrl"`
}

type DBStore struct{ access }

func NewDBStore(dir string) *DBStore { return &DBStore{access{store: NewStore(dir)}} }

func (s *DBStore) Add(alias, baseURL string) error {
	if strings.TrimSpace(alias) == "" {
		return NewValidationError("db alias is required")
	}
	if err := validateBaseURL(baseURL); err != nil {
		return err
	}
	return s.update(func(tx *Tx) error {
		if _, ok, err := tx.DB.Find(alias); err != nil {
			return err
		} else if ok {
			return NewValidationError(fmt.Sprintf("db alias %q already exists", alias))
		}
		tx.dbs = append(tx.dbs, DB{Alias: alias, BaseURL: baseURL})
		return tx.saveJSON(dbFile, tx.dbs)
	})
}

func (s *DBStore) Update(currentAlias, nextAlias, baseURL string) error {
	if strings.TrimSpace(currentAlias) == "" {
		return NewValidationError("current db alias is required")
	}
	if strings.TrimSpace(nextAlias) == "" {
		return NewValidationError("db alias is required")
	}
	if err := validateBaseURL(baseURL); err != nil {
		return err
	}
	return s.update(func(tx *Tx) error {
		if err := tx.read(dbFile, &tx.dbs); err != nil {
			return err
		}
		target := -1
		for i, it := range tx.dbs {
			if strings.EqualFold(it.Alias, currentAlias) {
				target = i
				continue
			}
			if strings.EqualFold(it.Alias, nextAlias) {
				return NewValidationError(fmt.Sprintf("db alias %q already exists", nextAlias))
			}
		}
		if !strings.EqualFold(currentAlias, nextAlias) {
			if err := tx.checkUnbound(nextAlias); err != nil {
				return err
			}
		}
		if target < 0 {
			return NewValidationError(fmt.Sprintf("db alias %q was not found", currentAlias))
		}
		updated := DB{Alias: nextAlias, BaseURL: baseURL}
		if updated == tx.dbs[target] {
			return nil
		}
		tx.dbs[target] = updated
		return tx.saveJSON(dbFile, tx.dbs)
	})
}

func (s *DBStore) List() (items []DB, err error) {
	err = s.view(func(tx *Tx) error {
		if err := tx.read(dbFile, &tx.dbs); err != nil {
			return err
		}
		if len(tx.dbs) == 0 {
			if err := tx.checkUnbound(""); err != nil {
				return err
			}
		}
		items = append([]DB{}, tx.dbs...)
		return nil
	})
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Alias) < strings.ToLower(items[j].Alias) })
	return items, err
}

func (s *DBStore) Remove(alias string) error {
	return s.update(func(tx *Tx) error {
		if err := tx.read(dbFile, &tx.dbs); err != nil {
			return err
		}
		n := len(tx.dbs)
		tx.dbs = slices.DeleteFunc(tx.dbs, func(it DB) bool { return strings.EqualFold(it.Alias, alias) })
		if len(tx.dbs) == n {
			return NewValidationError(fmt.Sprintf("db alias %q was not found", alias))
		}
		return tx.saveJSON(dbFile, tx.dbs)
	})
}

func (s *DBStore) Find(alias string) (db DB, found bool, err error) {
	err = s.view(func(tx *Tx) error {
		if err := tx.read(dbFile, &tx.dbs); err != nil {
			return err
		}
		for _, it := range tx.dbs {
			if strings.EqualFold(it.Alias, alias) {
				db, found = it, true
				return nil
			}
		}
		return tx.checkUnbound(alias)
	})
	return db, found, err
}

// A missing database must never silently inherit credentials left by
// a partial restore. An empty alias checks a completely empty DB list.
func (tx *Tx) checkUnbound(alias string) error {
	if err := tx.read(userFile, &tx.users); err != nil {
		return err
	}
	for _, user := range tx.users {
		if alias == "" || strings.EqualFold(user.DBAlias, alias) {
			return fmt.Errorf("%w: check %s and %s", ErrRecoveryRequired, dbFile, userFile)
		}
	}
	return nil
}

func validateBaseURL(raw string) error {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return NewValidationError("db url must be a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return NewValidationError("db url must start with http:// or https://")
	}
	if u.Host == "" {
		return NewValidationError("db url must include host")
	}
	return nil
}

// ValidateURL applies the stricter rules for setup and new CLI entry points.
// Legacy db add and TUI callers continue to use validateBaseURL.
func ValidateURL(raw string) error {
	if err := validateBaseURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return NewValidationError("db url must include a valid host")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return NewValidationError("db url port must be between 1 and 65535")
		}
	}
	if u.User != nil || strings.ContainsAny(raw, "?#") {
		return NewValidationError("db url cannot contain credentials, a query or a fragment")
	}
	return nil
}

func SameURL(a, b string) bool {
	normalize := func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return raw
		}
		u.Scheme = strings.ToLower(u.Scheme)
		u.Host = strings.ToLower(u.Host)
		return strings.TrimRight(u.String(), "/")
	}
	return normalize(a) == normalize(b)
}
