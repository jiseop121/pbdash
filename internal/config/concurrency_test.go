package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Each child waits on stdin so both processes are launched before either
// transaction starts. The crash case exits while holding the exclusive lock.
func TestConfigChildProcess(t *testing.T) {
	dir := os.Getenv("PBDASH_TEST_CHILD_DIR")
	if dir == "" {
		return
	}
	_, err := io.Copy(io.Discard, os.Stdin)
	require.NoError(t, err)
	s := NewStore(dir)
	alias := os.Getenv("PBDASH_TEST_ALIAS")
	if alias == "crash" {
		s.rename = func(tmp, dst string) error {
			if err := os.Rename(tmp, dst); err != nil {
				return err
			}
			if filepath.Base(dst) == dbFile {
				os.Exit(13)
			}
			return nil
		}
	}
	_, err = setup(t, s, DB{Alias: alias, BaseURL: os.Getenv("PBDASH_TEST_URL")}, Superuser{Email: "a@example.com", Password: "pw"}, true)
	if errors.Is(err, ErrSetupConflict) {
		fmt.Println("setup_conflict")
		return
	}
	require.NoError(t, err)
}

func configChild(t *testing.T, dir, alias, url string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestConfigChildProcess$")
	cmd.Env = append(os.Environ(), "PBDASH_TEST_CHILD_DIR="+dir, "PBDASH_TEST_ALIAS="+alias, "PBDASH_TEST_URL="+url)
	return cmd
}

func TestConcurrentSetupIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	for _, tc := range []struct {
		name, second     string
		count, conflicts int
	}{
		{"Success: independent aliases", "two", 2, 0},
		{"Failure: same alias different URL", "ONE", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			jobs := []*exec.Cmd{
				configChild(t, dir, "one", "https://example.com/one"),
				configChild(t, dir, tc.second, "https://example.com/two"),
			}
			outputs := make([]bytes.Buffer, len(jobs))
			var pipes []io.WriteCloser
			for i, job := range jobs {
				pipe, err := job.StdinPipe()
				require.NoError(t, err)
				pipes = append(pipes, pipe)
				job.Stdout = &outputs[i]
				job.Stderr = &outputs[i]
				require.NoError(t, job.Start())
			}
			for _, pipe := range pipes {
				require.NoError(t, pipe.Close())
			}
			conflicts := 0
			for i, job := range jobs {
				err := job.Wait()
				require.NoError(t, err, outputs[i].String())
				conflicts += bytes.Count(outputs[i].Bytes(), []byte("setup_conflict"))
			}
			assert.Equal(t, tc.conflicts, conflicts)
			dbs, err := NewStore(dir).Databases().List()
			require.NoError(t, err)
			require.Len(t, dbs, tc.count)
			for _, db := range dbs {
				user, ok, err := NewStore(dir).Accounts().Find(db.Alias, "root")
				require.NoError(t, err)
				assert.True(t, ok)
				assert.Equal(t, "pw", user.Password)
			}
		})
	}
}

func TestInterruptedSetupIntegration(t *testing.T) {
	t.Setenv(superuserKeyEnv, "")
	dir := t.TempDir()
	err := configChild(t, dir, "crash", "https://example.com").Run()
	var exit *exec.ExitError
	require.ErrorAs(t, err, &exit)
	require.Equal(t, 13, exit.ExitCode())
	assert.JSONEq(t, `["context.json","dbs.json","superusers.json","superusers.key"]`, string(fileBytes(t, dir, pendingFile)))
	_, err = NewStore(dir).Databases().List()
	assert.ErrorIs(t, err, ErrRecoveryRequired)
	assert.ErrorIs(t, newContextStore(dir).Clear(), ErrRecoveryRequired)
}
