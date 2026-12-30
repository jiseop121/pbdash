package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiseop121/pbdash/internal/apperr"
	"github.com/jiseop121/pbdash/internal/config"
	"github.com/stretchr/testify/require"
)

func TestInvalidLegacyCommandsAreSideEffectFree(t *testing.T) {
	home := t.TempDir()
	d := NewDispatcher(DispatcherConfig{DataDir: home, Stdout: &bytes.Buffer{}})
	require.NoError(t, d.Execute(t.Context(), "db add --alias dev --url https://example.org"))
	for _, line := range []string{
		`db remove --alias dev EXTRA --unknown`, `db remove --alias dev -- EXTRA`,
		`db remove --alias=dev -alias dev`, `"db remove"`, `"db remove" EXTRA --alias dev`,
		`db remove --alias "" dev`, `superuser add --db dev --alias root --email root@example.org --password --password-stdin`,
		`api records --collection posts --page zero`, `api records --collection posts --per-page 0`,
	} {
		err := d.Execute(t.Context(), line)
		require.Equal(t, 2, apperr.ExitCode(err), line)
	}
	dbs, err := d.dbStore.List()
	require.NoError(t, err)
	require.Len(t, dbs, 1)
	require.NoFileExists(t, filepath.Join(home, "superusers.json"))
	require.NoFileExists(t, filepath.Join(home, "superusers.key"))
}

func TestCompletionReloadsMetadataWithoutAKey(t *testing.T) {
	dir := t.TempDir()
	d := NewDispatcher(DispatcherConfig{DataDir: dir, Stdout: &bytes.Buffer{}})
	for _, alias := range []string{"dev", "prod"} {
		_, err := d.saveDBAlias(alias, "https://example.org")
		require.NoError(t, err)
		_, err = d.saveSuperuser(alias, alias+"-user", "user@example.org", "secret")
		require.NoError(t, err)
	}
	require.NoError(t, d.store.Update(t.Context(), func(tx *config.Tx) error {
		return tx.Context.Save(config.Context{DBAlias: "prod"})
	}))
	require.NoError(t, os.Remove(filepath.Join(dir, "superusers.key")))
	require.Equal(t, []string{"prod-user"}, d.Complete("api records --superuser "))
	require.Equal(t, []string{"dev-user"}, d.Complete("api records --db=dev --superuser "))
	require.NoError(t, d.Execute(t.Context(), "superuser list --db dev"))
	require.Equal(t, 1, apperr.ExitCode(d.Execute(t.Context(), "superuser remove --db dev --alias dev-user")))
	require.NoFileExists(t, filepath.Join(dir, "superusers.key"))
}

func TestHistorySkipsCredentialValues(t *testing.T) {
	for _, line := range []string{`superuser add --password value`, `superuser add --pass\word=secret`, `superuser add -password "broken`} {
		require.False(t, safeForHistory(line))
	}
	require.True(t, safeForHistory("db list"))
}

func TestParseEmptyQuotedValues(t *testing.T) {
	args, err := ParseCommandLine(`one '' two ""`)
	require.NoError(t, err)
	require.Equal(t, []string{"one", "", "two", ""}, args)
}

func TestLegacyLiteralFlagValues(t *testing.T) {
	dir := t.TempDir()
	d := NewDispatcher(DispatcherConfig{DataDir: dir, Stdout: &bytes.Buffer{}})
	require.NoError(t, d.Execute(t.Context(), "db add --alias dev --url https://example.org"))
	require.NoError(t, d.Execute(t.Context(), `superuser add --db dev --alias ops --email ops@example.org --password "--literal"`))
	u, ok, err := d.suStore.Find("dev", "ops")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "--literal", u.Password)
	require.Equal(t, 2, apperr.ExitCode(d.Execute(t.Context(), "db remove --alias --alias")))
}

func TestUnchangedContextReportsNoChange(t *testing.T) {
	d := NewDispatcher(DispatcherConfig{DataDir: t.TempDir(), Stdout: &bytes.Buffer{}})
	for _, line := range []string{"context clear", "context unsave"} {
		r, err := d.RunLine(t.Context(), line)
		require.NoError(t, err)
		require.Equal(t, map[string]any{"changed": false}, r.Data)
	}
}
