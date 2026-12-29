package config

import (
	"net/mail"
	"strings"
)

// Resolve applies precedence independently for each alias, without using the
// default account for a different database.
func Resolve(explicit, session, saved Context) Context {
	result := Context{DBAlias: explicit.DBAlias, SuperuserAlias: explicit.SuperuserAlias}
	for _, source := range []Context{session, saved} {
		if result.DBAlias == "" {
			result.DBAlias = source.DBAlias
		}
		if result.SuperuserAlias == "" && result.DBAlias != "" && strings.EqualFold(source.DBAlias, result.DBAlias) {
			result.SuperuserAlias = source.SuperuserAlias
		}
	}
	return result
}

func ValidateEmail(email string) error {
	a, err := mail.ParseAddress(email)
	if err != nil || a.Address != email {
		return NewValidationError("a valid email address is required")
	}
	return nil
}

func (tx *Tx) Setup(db DB, su Superuser, makeDefault bool) (bool, error) {
	if err := ValidateURL(db.BaseURL); err != nil {
		return false, err
	}
	if err := ValidateEmail(su.Email); err != nil {
		return false, err
	}
	if su.Alias == "" {
		su.Alias = "root"
	}
	if strings.TrimSpace(db.Alias) == "" || strings.TrimSpace(su.Alias) == "" || su.Password == "" {
		return false, NewValidationError("db, superuser and password are required")
	}

	existing, hasDB, err := tx.DB.Find(db.Alias)
	if err != nil {
		return false, err
	}
	if hasDB {
		if !SameURL(existing.BaseURL, db.BaseURL) {
			return false, ErrSetupConflict
		}
		db = existing
	}
	user, found, err := tx.SU.Find(db.Alias, su.Alias)
	if err != nil {
		return false, err
	}
	if found && (!hasDB || su.Email != user.Email || su.Password != user.Password) {
		return false, ErrSetupConflict
	}
	if !hasDB {
		if err := tx.DB.Add(db.Alias, db.BaseURL); err != nil {
			return false, err
		}
	}
	if !found {
		user, err = tx.SU.AddReturning(db.Alias, su.Alias, su.Email, su.Password)
		if err != nil {
			return false, err
		}
	}
	if makeDefault {
		saved, ok, err := tx.Context.Load()
		if err != nil {
			return false, err
		}
		if !ok || !strings.EqualFold(saved.DBAlias, db.Alias) || !strings.EqualFold(saved.SuperuserAlias, user.Alias) {
			if err = tx.Context.Save(Context{DBAlias: db.Alias, SuperuserAlias: user.Alias}); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	return !found, nil
}
