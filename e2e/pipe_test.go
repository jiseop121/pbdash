//go:build integration && unix

package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClosedStdout(t *testing.T) {
	bin := cliBinary(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "commands")
	require.NoError(t, os.WriteFile(script, []byte("version\ndb add --alias late --url https://example.org\n"), 0600))
	for _, args := range [][]string{{"--jsonl", script}, {"--json", "version"}} {
		t.Run(args[0], func(t *testing.T) {
			r, w, err := os.Pipe()
			require.NoError(t, err)
			defer w.Close()
			require.NoError(t, r.Close())
			cmd := exec.CommandContext(t.Context(), bin, args...)
			cmd.Env = append(os.Environ(), "PBDASH_HOME="+dir)
			var stderr bytes.Buffer
			cmd.Stdout = w
			cmd.Stderr = &stderr
			var exit *exec.ExitError
			require.ErrorAs(t, cmd.Run(), &exit)
			require.Equal(t, 1, exit.ExitCode(), exit.Error())
			require.Equal(t, 1, strings.Count(stderr.String(), "\n"))
			var response struct{ Error struct{ Kind, Code string } }
			require.NoError(t, json.Unmarshal(stderr.Bytes(), &response))
			require.Equal(t, "runtime", response.Error.Kind)
			require.Equal(t, "output_failed", response.Error.Code)
			require.NoFileExists(t, filepath.Join(dir, "dbs.json"))
		})
	}
}
