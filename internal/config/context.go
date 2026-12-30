package config

import (
	"strings"
	"time"
)

type Context struct {
	DBAlias        string `json:"dbAlias"`
	SuperuserAlias string `json:"superuserAlias,omitempty"`
	UpdatedAt      string `json:"updatedAt"`
}

type ContextStore struct{ access }

func NewContextStore(dir string) *ContextStore { return &ContextStore{access{store: NewStore(dir)}} }

func (s *ContextStore) Load() (saved Context, found bool, err error) {
	err = s.view(func(tx *Tx) error {
		if err := tx.read(contextFile, &tx.saved); err != nil {
			return err
		}
		if strings.TrimSpace(tx.saved.DBAlias) != "" {
			saved, found = tx.saved, true
		}
		return nil
	})
	return saved, found, err
}

func (s *ContextStore) Save(ctx Context) error {
	if strings.TrimSpace(ctx.DBAlias) == "" {
		return NewValidationError("context db alias is required")
	}
	return s.update(func(tx *Tx) error {
		if err := tx.read(contextFile, nil); err != nil {
			return err
		}
		if strings.TrimSpace(ctx.UpdatedAt) == "" {
			ctx.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		}
		tx.saved = ctx
		return tx.saveJSON(contextFile, ctx)
	})
}

func (s *ContextStore) Clear() error {
	return s.update(func(tx *Tx) error {
		if err := tx.read(contextFile, nil); err != nil {
			return err
		}
		tx.saved = Context{}
		tx.setChange(contextFile, nil)
		return nil
	})
}
