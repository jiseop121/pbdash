package config

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup(t *testing.T, s *Store, db DB, user Superuser, makeDefault bool) (changed bool, err error) {
	t.Helper()
	err = s.Update(t.Context(), func(tx *Tx) error {
		var e error
		changed, e = tx.Setup(db, user, makeDefault)
		return e
	})
	return
}

func fileBytes(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return data
}

func TestSetupIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := filepath.Join(t.TempDir(), "home")
	s := NewStore(dir)
	err := s.View(t.Context(), func(tx *Tx) error {
		dbs, err := tx.DB.List()
		assert.Empty(t, dbs)
		return err
	})
	require.NoError(t, err)
	require.NoDirExists(t, dir)

	db := DB{"dev", "https://Example.com/pb"}
	user := Superuser{Alias: "Root", Email: "root@example.com", Password: " pass "}
	changed, err := setup(t, s, db, user, false)
	require.NoError(t, err)
	require.True(t, changed)
	require.NoFileExists(t, filepath.Join(dir, "context.json"))
	files := []string{"dbs.json", "superusers.json", "superusers.key", "config.lock"}
	saved := map[string]os.FileInfo{}
	for _, name := range files {
		st, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0600), st.Mode().Perm())
		saved[name] = st
	}
	db = DB{"DEV", "HTTPS://example.COM/pb/"}
	user.Alias = "root"
	changed, err = setup(t, s, db, user, true)
	require.NoError(t, err)
	require.True(t, changed)
	ctx, ok, err := newContextStore(dir).Load()
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "dev", ctx.DBAlias)
	assert.Equal(t, "Root", ctx.SuperuserAlias)
	saved["context.json"], err = os.Stat(filepath.Join(dir, "context.json"))
	require.NoError(t, err)

	changed, err = setup(t, s, db, user, true)
	require.NoError(t, err)
	assert.False(t, changed)
	for _, tc := range []struct{ name, url, email, password string }{
		{"URL", "https://example.com/PB", user.Email, user.Password},
		{"email", db.BaseURL, "other@example.com", user.Password},
		{"password", db.BaseURL, user.Email, "pass"},
	} {
		t.Run("Failure: different "+tc.name, func(t *testing.T) {
			_, err := setup(t, s, DB{db.Alias, tc.url}, Superuser{Alias: user.Alias, Email: tc.email, Password: tc.password}, true)
			require.ErrorIs(t, err, ErrSetupConflict)
			assert.NotContains(t, err.Error(), tc.password)
		})
	}
	for name, orig := range saved {
		current, err := os.Stat(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.True(t, os.SameFile(orig, current), name)
	}
	user.Alias = "other"
	changed, err = setup(t, s, db, user, false)
	require.NoError(t, err)
	assert.True(t, changed)
	found, ok, err := NewStore(dir).Accounts().Find("dev", "ROOT")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, user.Password, found.Password)
	require.NoFileExists(t, filepath.Join(dir, "config.pending"))
}

func TestCredentialSnapshotIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := t.TempDir()
	s := NewStore(dir)
	su := s.Accounts()
	_, err := su.Add("dev", "Root", "a@example.com", "p1")
	require.NoError(t, err)
	keyPath := filepath.Join(dir, "superusers.key")
	snapshot := fileBytes(t, dir, "superusers.json")
	var password func() (string, error)
	err = s.View(t.Context(), func(tx *Tx) error {
		meta, read, found, err := tx.Credential("DEV", "root")
		require.NoError(t, err)
		require.True(t, found)
		assert.Empty(t, meta.Password)
		assert.NotEmpty(t, meta.PasswordEnc)
		password = read
		return nil
	})
	require.NoError(t, err)
	require.NoError(t, os.Remove(keyPath))
	got, err := password()
	require.NoError(t, err)
	assert.Equal(t, "p1", got)

	for _, key := range []string{"", "invalid", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("X", 32)))} {
		t.Setenv(superuserKeyEnv, key)
		users, err := su.ListByDB("dev")
		require.NoError(t, err)
		require.Equal(t, []Superuser{{DBAlias: "dev", Alias: "Root", Email: "a@example.com"}}, users)
		_, _, err = su.Find("dev", "Root")
		require.Error(t, err)
		require.Error(t, su.Remove("dev", "Root"))
		_, err = su.Add("dev", "x", "x@example.com", "p2")
		require.Error(t, err)
		_, err = su.Update("dev", "Root", "other", "x@example.com", "new")
		require.Error(t, err)
		require.Error(t, su.ReassignDBAlias("dev", "prod"))
		require.NoFileExists(t, keyPath)
		assert.Equal(t, snapshot, fileBytes(t, dir, "superusers.json"))
	}
}

func TestLockAndRecoveryIntegration(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	s.lockTimeout = time.Millisecond
	unexpected := func(*Tx) error { t.Fatal("unexpected callback"); return nil }
	err := s.View(t.Context(), func(tx *Tx) error {
		require.NoError(t, s.View(t.Context(), func(*Tx) error { return nil }))
		assert.ErrorIs(t, s.Update(t.Context(), unexpected), ErrBusy)
		assert.Error(t, tx.DB.Add("bad", "https://example.com"))
		return nil
	})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, s.Update(ctx, unexpected), context.Canceled)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.pending"), []byte("secret"), 0600))
	require.ErrorIs(t, s.View(t.Context(), unexpected), ErrRecoveryRequired)
	err = s.Update(t.Context(), unexpected)
	require.ErrorIs(t, err, ErrRecoveryRequired)
	assert.NotContains(t, err.Error(), "secret")
	require.NoFileExists(t, filepath.Join(dir, "dbs.json"))
}

func TestRollbackIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	for _, failRestore := range []bool{false, true} {
		dir := t.TempDir()
		s := NewStore(dir)
		s.lockTimeout = time.Millisecond
		require.NoError(t, NewStore(dir).Databases().Add("old", "https://example.com"))
		orig := fileBytes(t, dir, "dbs.json")
		injected := errors.New("injected failure")
		renames := 0
		s.rename = func(from, to string) error {
			if filepath.Base(to) == "config.pending" {
				return os.Rename(from, to)
			}
			assert.FileExists(t, filepath.Join(dir, "config.pending"))
			assert.NotContains(t, string(fileBytes(t, dir, "config.pending")), "private")
			assert.ErrorIs(t, s.View(t.Context(), func(*Tx) error { return nil }), ErrBusy)
			renames++
			if renames == 3 || failRestore && renames > 3 {
				return injected
			}
			return os.Rename(from, to)
		}
		_, err := setup(t, s, DB{"new", "https://example.com"}, Superuser{Alias: "new", Email: "new@example.com", Password: "private"}, true)
		if failRestore {
			require.ErrorIs(t, err, ErrRecoveryRequired)
			require.FileExists(t, filepath.Join(dir, "config.pending"))
			assert.NotContains(t, err.Error(), dir)
			continue
		}
		require.ErrorIs(t, err, injected)
		assert.Equal(t, orig, fileBytes(t, dir, "dbs.json"))
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Len(t, entries, 2)
	}
}

func TestValidateURL(t *testing.T) {
	for _, raw := range []string{"http://user:pw@example.com", "http://example.com/?", "https://example.com/#", "https://x/pb?a=foo", "http://:80", "ftp://example.com"} {
		assert.Error(t, ValidateURL(raw), raw)
	}
	for _, raw := range []string{"https://EXAMPLE.COM/pb/", "http://127.0.0.1:8090", "http://[::1]/test%2F"} {
		assert.NoError(t, ValidateURL(raw), raw)
	}
	assert.True(t, SameURL("HTTP://EXAMPLE.com/pb//", "http://example.COM/pb"))
	for _, raw := range []string{"http://example.com:80/pb", "https://example.com/pb", "http://example.com/PB", "http://example.com/pb%2F"} {
		assert.False(t, SameURL("http://example.com/pb", raw), raw)
	}
}

func TestCanceledSetupLeavesOnlyLockIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := t.TempDir()
	s := NewStore(dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	err := s.Update(ctx, func(tx *Tx) error {
		_, err := tx.Setup(DB{"dev", "https://example.com"}, Superuser{Email: "a@example.com", Password: "pw"}, true)
		require.NoError(t, err)
		cancel()
		return nil
	})
	require.ErrorIs(t, err, context.Canceled)
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, "config.lock", files[0].Name())
}
