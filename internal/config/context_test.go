package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newContextStore(dir string) *ContextStore {
	return &ContextStore{access{store: NewStore(dir)}}
}

func TestContextStoreSaveLoadAndClear(t *testing.T) {
	dir := t.TempDir()
	store := newContextStore(dir)

	if err := store.Save(Context{DBAlias: "dev", SuperuserAlias: "root"}); err != nil {
		t.Fatalf("save: %v", err)
	}

	ctx, ok, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !ok {
		t.Fatalf("expected context to exist")
	}
	if ctx.DBAlias != "dev" || ctx.SuperuserAlias != "root" {
		t.Fatalf("unexpected context: %+v", ctx)
	}
	if strings.TrimSpace(ctx.UpdatedAt) == "" {
		t.Fatalf("expected updatedAt to be populated")
	}

	if err := store.Clear(); err != nil {
		t.Fatalf("clear: %v", err)
	}
	_, ok, err = store.Load()
	if err != nil {
		t.Fatalf("load after clear: %v", err)
	}
	if ok {
		t.Fatalf("expected context to be removed")
	}
}

func TestContextStoreSaveRequiresDBAlias(t *testing.T) {
	store := newContextStore(t.TempDir())
	if err := store.Save(Context{}); err == nil {
		t.Fatalf("expected validation error")
	}
}

func TestContextStoreLoadTreatsEmptyAsMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "context.json")
	if err := os.WriteFile(path, []byte("\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	store := newContextStore(dir)
	_, ok, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if ok {
		t.Fatalf("expected no saved context")
	}
}

func TestContextRecoveryUsesOneSnapshotIntegration(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, contextFile), []byte("{"), 0600))
	s := NewStore(dir)
	reads := 0
	s.readFile = func(path string) ([]byte, error) {
		reads++
		return os.ReadFile(path)
	}
	err := s.Update(t.Context(), func(tx *Tx) error {
		for range 2 {
			_, _, err := tx.Context.Load()
			require.Error(t, err)
		}
		require.NoError(t, tx.Context.Save(Context{DBAlias: "dev"}))
		saved, found, err := tx.Context.Load()
		require.True(t, found)
		assert.Equal(t, "dev", saved.DBAlias)
		return err
	})
	require.NoError(t, err)
	assert.Equal(t, 1, reads)
}
