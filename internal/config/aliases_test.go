package config

import (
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
	user, found, err := NewSuperuserStore(dir).Find("qa", "ops")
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
