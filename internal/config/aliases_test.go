package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAliasChangesIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := t.TempDir()
	s := NewStore(dir)
	_, err := setup(t, s, DB{"dev", "https://example.com/pb"}, Superuser{Alias: "root", Email: "a@example.com", Password: "pw"}, false)
	require.NoError(t, err)
	before := fileBytes(t, dir, dbFile)

	err = s.Update(t.Context(), func(tx *Tx) error {
		_, err := tx.ChangeDB("dev", "qa", "https://example.com/other", false)
		return err
	})
	var invalid *ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, before, fileBytes(t, dir, dbFile))
	require.NoError(t, s.Update(t.Context(), func(tx *Tx) error {
		_, err := tx.ChangeDB("dev", "qa", "HTTPS://EXAMPLE.COM/pb/", false)
		require.NoError(t, err)
		_, err = tx.ChangeDB("qa", "", "https://example.com/other", true)
		require.NoError(t, err)
		user, err := tx.ChangeAccount("qa", "root", "ops", "", "")
		require.NoError(t, err)
		assert.Equal(t, Superuser{DBAlias: "qa", Alias: "ops", Email: "a@example.com"}, user)
		selected, err := tx.Select("QA", "Ops")
		assert.Equal(t, Context{DBAlias: "qa", SuperuserAlias: "ops"}, selected)
		return err
	}))
	user, found, err := NewStore(dir).Accounts().Find("qa", "ops")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "pw", user.Password)
}

func TestRetarget(t *testing.T) {
	current := Context{DBAlias: "dev", SuperuserAlias: "ops", UpdatedAt: "old"}
	for _, tc := range []struct {
		name string
		old  Context
		next string
		want Context
	}{
		{"other db", Context{DBAlias: "prod"}, "", current},
		{"other account", Context{DBAlias: "dev", SuperuserAlias: "root"}, "", current},
		{"drop db", Context{DBAlias: "Dev"}, "", Context{}},
		{"drop account", Context{DBAlias: "dev", SuperuserAlias: "ops"}, "", Context{DBAlias: "dev"}},
		{"rename db", Context{DBAlias: "Dev"}, "qa", Context{DBAlias: "qa", SuperuserAlias: "ops"}},
		{"rename account", Context{DBAlias: "dev", SuperuserAlias: "OPS"}, "root", Context{DBAlias: "dev", SuperuserAlias: "root"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Retarget(current, tc.old, tc.next))
		})
	}
}

func TestUnicodeAliasRoundTrip(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	store := NewStore(t.TempDir())
	for _, name := range []string{"i", "İ"} {
		db := DB{Alias: name, BaseURL: "https://example.org"}
		for _, account := range []string{"i", "İ"} {
			changed, err := setup(t, store, db, Superuser{Alias: account, Email: "bot@example.org", Password: "test"}, true)
			require.NoError(t, err)
			require.True(t, changed)
		}
	}
	dbs, err := store.Databases().List()
	require.NoError(t, err)
	require.Len(t, dbs, 2)
	require.NoError(t, store.Update(t.Context(), func(tx *Tx) error {
		_, err := tx.ChangeDB("İ", "prod", "", false)
		return err
	}))
	for _, name := range []string{"I", "prod"} {
		users, err := store.Accounts().ListByDB(name)
		require.NoError(t, err)
		require.Len(t, users, 2)
		user, ok, err := store.Accounts().Metadata(name, "İ")
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, "İ", user.Alias)
	}
}

func TestDuplicateDetectionMatchesLookup(t *testing.T) {
	for _, pair := range [][2]string{{"i", "İ"}, {"İ", "i"}, {"Σ", "ς"}, {"σ", "ς"}, {"S", "ſ"}, {"K", "K"}, {"DEV", "dev"}, {"개발", "개발"}} {
		tx := Tx{dbs: []DB{{pair[0], "https://one.test"}, {pair[1], "https://two.test"}}, users: []Superuser{
			{DBAlias: "dev", Alias: pair[0], Password: "test"}, {DBAlias: "DEV", Alias: pair[1], Password: "test"},
		}}
		for _, file := range []string{dbFile, userFile} {
			assert.Equal(t, !strings.EqualFold(pair[0], pair[1]), tx.validEntries(file), "%s %q", file, pair)
		}
	}
}
