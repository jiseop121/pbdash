package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDamagedListsRequireRecovery(t *testing.T) {
	for _, file := range []string{dbFile, userFile} {
		for _, data := range []string{"", " \n", "null", "{", "[null]"} {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(data), 0600))
			store := NewStore(dir)
			err := store.Databases().Add("dev", "https://new.example.org")
			assert.ErrorIs(t, err, ErrRecoveryRequired, "%s %q", file, data)
			assert.Equal(t, data, string(fileBytes(t, dir, file)))
		}
	}
}

func TestOrphanedCredentialsCannotBeRebound(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	for _, op := range []string{"add", "rename", "setup", "different account", "missing file"} {
		t.Run(op, func(t *testing.T) {
			dir := t.TempDir()
			store := NewStore(dir)
			db, user := DB{"dev", "https://old.example.org"}, Superuser{Alias: "root", Email: "root@example.org", Password: "test"}
			_, err := setup(t, store, db, user, true)
			require.NoError(t, err)
			path := filepath.Join(dir, dbFile)
			if op == "missing file" {
				require.NoError(t, os.Remove(path))
			} else {
				require.NoError(t, os.WriteFile(path, []byte(`[{"alias":"other","baseUrl":"https://new.example.org"}]`), 0600))
			}
			before := map[string]string{}
			for _, file := range []string{dbFile, userFile, contextFile, keyFile} {
				data, _ := os.ReadFile(filepath.Join(dir, file))
				before[file] = string(data)
			}
			db = DB{"DEV", "https://new.example.org"}
			switch op {
			case "rename":
				err = store.Update(t.Context(), func(tx *Tx) error { _, e := tx.ChangeDB("other", "DEV", "", true); return e })
			case "setup", "different account":
				if op == "different account" {
					user.Alias = "second"
				}
				_, err = setup(t, store, db, user, true)
			default:
				err = store.Databases().Add(db.Alias, db.BaseURL)
			}
			require.ErrorIs(t, err, ErrRecoveryRequired)
			for file, want := range before {
				data, readErr := os.ReadFile(filepath.Join(dir, file))
				if want == "" {
					require.ErrorIs(t, readErr, os.ErrNotExist)
				} else {
					require.NoError(t, readErr)
					assert.Equal(t, want, string(data))
				}
			}
		})
	}
}

func TestAliasCascadeIsOwnedByConfig(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := t.TempDir()
	store := NewStore(dir)
	_, err := setup(t, store, DB{"dev", "https://example.org"}, Superuser{Alias: "root", Email: "root@example.org", Password: "test"}, true)
	require.NoError(t, err)
	require.NoError(t, store.Update(t.Context(), func(tx *Tx) error {
		_, err := tx.ChangeDB("dev", "prod", "", false)
		require.NoError(t, err)
		_, err = tx.ChangeAccount("prod", "root", "ops", "", "")
		return err
	}))
	saved, found, err := newContextStore(dir).Load()
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "prod", saved.DBAlias)
	assert.Equal(t, "ops", saved.SuperuserAlias)
	require.NoError(t, store.Update(t.Context(), func(tx *Tx) error {
		tx.Session = saved
		require.NoError(t, tx.RemoveAccount("prod", "ops"))
		assert.Equal(t, Context{DBAlias: "prod"}, tx.Session)
		require.NoError(t, tx.RemoveDB("prod"))
		assert.Empty(t, tx.Session)
		return nil
	}))
	require.NoFileExists(t, filepath.Join(dir, contextFile))
}
