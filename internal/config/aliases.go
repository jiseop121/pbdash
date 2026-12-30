package config

import "strings"

// Retarget applies the same rename/removal to the session and saved default.
// An empty old account denotes a change to the whole database.
func Retarget(current, old Context, next string) Context {
	if !strings.EqualFold(current.DBAlias, old.DBAlias) {
		return current
	}
	if old.SuperuserAlias == "" {
		if next == "" {
			return Context{}
		}
		current.DBAlias = next
	} else if strings.EqualFold(current.SuperuserAlias, old.SuperuserAlias) {
		current.SuperuserAlias = next
	} else {
		return current
	}
	current.UpdatedAt = ""
	return current
}

func (tx *Tx) ChangeDB(alias, next, url string, reuse bool) (DB, error) {
	old, ok, err := tx.DB.Find(alias)
	if err != nil {
		return DB{}, err
	}
	if !ok {
		return DB{}, NewValidationError("db alias was not found")
	}
	if next == "" {
		next = old.Alias
	}
	if url == "" {
		url = old.BaseURL
	}
	if !reuse && !SameURL(old.BaseURL, url) {
		users, err := tx.SU.ListByDB(old.Alias)
		if err != nil {
			return DB{}, err
		}
		if len(users) > 0 {
			return DB{}, NewValidationError("changing this server requires --reuse-credentials")
		}
	}
	if err := tx.DB.Update(old.Alias, next, url); err != nil {
		return DB{}, err
	}
	if old.Alias != next {
		if err := tx.SU.ReassignDBAlias(old.Alias, next); err != nil {
			return DB{}, err
		}
	}
	return DB{Alias: next, BaseURL: url}, tx.retarget(Context{DBAlias: old.Alias}, next)
}

func (tx *Tx) ChangeAccount(db, alias, next, email, password string) (Superuser, error) {
	old, found, err := tx.SU.Metadata(db, alias)
	if err != nil {
		return Superuser{}, err
	}
	if !found {
		return Superuser{}, NewValidationError("superuser alias was not found")
	}
	if next == "" {
		next = old.Alias
	}
	if email == "" {
		email = old.Email
	}
	user, err := tx.SU.UpdateReturning(db, alias, next, email, password)
	if err != nil {
		return Superuser{}, err
	}
	return user, tx.retarget(Context{DBAlias: db, SuperuserAlias: alias}, next)
}

func (tx *Tx) RemoveDB(alias string) error {
	if err := tx.DB.Remove(alias); err != nil {
		return err
	}
	if err := tx.SU.RemoveByDB(alias); err != nil {
		return err
	}
	return tx.retarget(Context{DBAlias: alias}, "")
}

func (tx *Tx) RemoveAccount(db, alias string) error {
	if err := tx.SU.Remove(db, alias); err != nil {
		return err
	}
	return tx.retarget(Context{DBAlias: db, SuperuserAlias: alias}, "")
}

func (tx *Tx) retarget(old Context, next string) error {
	saved, _, err := tx.Context.Load()
	if err != nil {
		return err
	}
	tx.Session = Retarget(tx.Session, old, next)
	updated := Retarget(saved, old, next)
	if saved.DBAlias == updated.DBAlias && saved.SuperuserAlias == updated.SuperuserAlias {
		return nil
	}
	if updated.DBAlias == "" {
		return tx.Context.Clear()
	}
	return tx.Context.Save(updated)
}

// Select validates both aliases without accessing the credential key.
func (tx *Tx) Select(db, account string) (Context, error) {
	item, ok, err := tx.DB.Find(db)
	if err != nil {
		return Context{}, err
	}
	if !ok {
		return Context{}, NewValidationError("db alias was not found")
	}
	selected := Context{DBAlias: item.Alias}
	if account != "" {
		user, found, err := tx.SU.Metadata(db, account)
		if err != nil {
			return Context{}, err
		}
		if !found {
			return Context{}, NewValidationError("superuser alias was not found for this db")
		}
		selected.SuperuserAlias = user.Alias
	}
	return selected, nil
}
