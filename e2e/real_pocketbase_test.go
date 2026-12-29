//go:build e2e

package e2e

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPBDashRealPocketBaseSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("skip e2e test in short mode")
	}

	bin := filepath.Join(t.TempDir(), "pbdash")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/pbdash").CombinedOutput()
	require.NoError(t, err, "%s", out)
	baseURL := startPocketBase(t)
	isolated := func(t *testing.T) testCLI {
		t.Helper()
		return testCLI{bin, filepath.Join(t.TempDir(), "pbdash-home")}
	}

	t.Run("legacy commands and scripts", func(t *testing.T) {
		cli := isolated(t)
		run := func(line string) string {
			t.Helper()
			return cli.run(t, 0, "", "-c", line)
		}
		version := strings.TrimSpace(run("version"))
		require.NotEmpty(t, version)
		assert.Contains(t, run("help"), "api record")
		run("db add --alias local --url " + baseURL)
		assert.Contains(t, run("db list"), "local")
		run("superuser add --db local --alias root --email " + email + " --password " + password)
		assert.Contains(t, run("superuser list --db local"), email)
		assert.Contains(t, run("api collections --db local --superuser root"), "posts")
		assert.Contains(t, run("api collection --db local --superuser root --name posts"), "posts")

		csvPath := filepath.Join(t.TempDir(), "posts.csv")
		summary := run(fmt.Sprintf(`api records --db local --superuser root --collection posts --page 1 --per-page 10 --sort -score --filter "status = 'open'" --format csv --out '%s'`, csvPath))
		require.Contains(t, summary, "Exported 2 rows")
		rows, err := csv.NewReader(strings.NewReader(readFile(t, csvPath))).ReadAll()
		require.NoError(t, err)
		require.Len(t, rows, 3)
		require.GreaterOrEqual(t, len(rows[0]), 2)
		assert.Equal(t, []string{"id", "title"}, rows[0][:2])
		assert.Equal(t, []string{secondID, "Beta"}, rows[1][:2])
		assert.Equal(t, []string{firstID, "Alpha"}, rows[2][:2])

		mdPath := filepath.Join(t.TempDir(), "post.md")
		summary = run(fmt.Sprintf("api record --db local --superuser root --collection posts --id %s --format markdown --out '%s'", rows[1][0], mdPath))
		assert.Contains(t, summary, "Exported 1 rows")
		assert.Contains(t, readFile(t, mdPath), secondID)

		script := writeScript(t, "# smoke\nversion\ndb list\ncontext use --db local --superuser root\napi record --collection posts --id "+firstID+"\n")
		output := cli.run(t, 0, "", script)
		assert.Contains(t, output, version)
		assert.Contains(t, output, "local")
		assert.Contains(t, output, "Alpha")
		run("superuser remove --db local --alias root")
		run("db remove --alias local")
		assert.NotContains(t, run("db list"), "local")
	})

}

type testCLI struct {
	bin, home string
}

func (cli testCLI) run(t *testing.T, code int, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), cli.bin, args...)
	cmd.Dir = filepath.Dir(cli.home)
	cmd.Env = append(cmd.Environ(), "PBDASH_HOME="+cli.home, "PBDASH_SUPERUSER_KEY_B64=")
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if code != 0 {
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit)
		require.Equal(t, code, exit.ExitCode(), "stdout=%s stderr=%s", &stdout, &stderr)
	} else {
		require.NoError(t, err, "stdout=%s stderr=%s", &stdout, &stderr)
	}
	for _, secret := range []string{password, "incorrect-password"} {
		assert.NotContains(t, stdout.String(), secret)
		assert.NotContains(t, stderr.String(), secret)
	}
	if code != 0 && args[0] != "--jsonl" {
		require.Empty(t, stdout.String())
		return stderr.String()
	}
	require.Empty(t, stderr.String())
	return stdout.String()
}

func writeScript(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "smoke.script")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}
