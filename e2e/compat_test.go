//go:build integration

package e2e

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "pbdash")
	out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/pbdash").CombinedOutput()
	require.NoError(t, err, "%s", out)
	return bin
}

func TestLegacyCompatibility(t *testing.T) {
	base := os.Getenv("PBDASH_BASELINE_BIN")
	if base == "" {
		t.Skip("run scripts/test_compat.sh to build the reference binary")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			io.WriteString(w, `{"token":"test"}`)
			return
		}
		body := `{"id":"1","title":"one | two","ok":true,"foo":{"rank":1.00},"price":3.00,"qty":1000000}`
		if strings.HasSuffix(r.URL.Path, "collections") || strings.HasSuffix(r.URL.Path, "records") {
			body = `{"items":[` + body + `],"page":1,"perPage":20,"totalPages":1,"totalItems":1}`
		}
		io.WriteString(w, body)
	}))
	defer server.Close()

	root := t.TempDir()
	for name, content := range map[string]string{
		"api": "# 한글\n\nversion\nexit\ninvalid\n", "ctx": "context use --db dev --superuser root\ncontext save\ncontext show\n",
		"bad": "unknown-command\nversion\nquit\n", "empty": "", "nonutf8": "\xff",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0600))
	}
	commands := [][]string{{}, {"-repl"}, {"-c", "version"}, {"version"}, {"--version"}, {"api"}, {"-c", "pbdash version"}, {"-c", "version", "file"}, {"bad"}, {"empty"}, {"nonutf8"}, {"-h"}, {"help"}, {"--help"}, {"-c", "help"}}
	add := func(lines ...string) {
		for _, line := range lines {
			commands = append(commands, []string{"-c", line})
		}
	}
	add("db add --alias dev --url "+server.URL, "db list", "superuser add --db dev --alias root --email root@example.org --password --valid-password", "superuser list --db dev", "context show", "context use --db dev --superuser root")
	commands = append(commands, []string{"ctx"})
	for _, query := range []string{"collections", "collection --name posts", `records --collection posts --filter "status = 'open'" --sort -created --page 1 --per-page 20 --view auto`, "record --collection posts --id 1", "records --collection posts --view table"} {
		for _, format := range []string{"", " --format csv --out data.csv", " --format markdown --out data.md"} {
			add("api " + query + format)
		}
	}
	add("api records --collection posts --view tui", "context show", "context clear", "context unsave", "superuser remove --db dev --alias root", "db remove --alias dev", "db list")
	commands = append(commands, []string{"--version"})

	type result struct {
		Code                    int
		Out, Err, CSV, Markdown string
	}
	run := func(bin string) []result {
		home := filepath.Join(root, "config")
		var results []result
		for i, args := range commands {
			if i == len(commands)-1 {
				require.NoError(t, os.WriteFile(filepath.Join(home, "context.json"), []byte("{bad"), 0600))
			}
			cmd := exec.CommandContext(t.Context(), bin, args...)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "PBDASH_HOME="+home, "PBDASH_SUPERUSER_KEY_B64=")
			if len(args) > 0 && args[0] == "-repl" {
				cmd.Stdin = strings.NewReader("version\nunknown-command\nversion\nquit\n")
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				var e *exec.ExitError
				require.ErrorAs(t, err, &e)
			}
			r := result{Code: cmd.ProcessState.ExitCode(), Out: stdout.String(), Err: stderr.String()}
			if len(args) > 0 {
				switch args[len(args)-1] {
				case "-h", "help", "--help":
					require.Contains(t, r.Out, "pbdash command reference")
					r.Out = "" // new commands may extend the reference
				}
			}
			for name, dest := range map[string]*string{"data.csv": &r.CSV, "data.md": &r.Markdown} {
				file := filepath.Join(root, name)
				data, err := os.ReadFile(file)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				require.NoError(t, err)
				*dest = string(data)
				require.NoError(t, os.Remove(file))
			}
			results = append(results, r)
		}
		require.NoError(t, os.RemoveAll(home))
		return results
	}
	bin := buildCLI(t)
	want, got := run(base), run(bin)
	for i, args := range commands {
		require.Equal(t, want[i], got[i], "command %q", args)
	}
	t.Logf("%d legacy invocations matched", len(commands))

	// The removed reservation still exits with a usage error, with a new diagnostic.
	for _, args := range [][]string{{"-ui"}, {"-ui", "-repl"}} {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = append(os.Environ(), "PBDASH_HOME="+t.TempDir())
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		require.Error(t, err)
		require.Equal(t, 2, cmd.ProcessState.ExitCode())
		require.Empty(t, out)
		require.Contains(t, stderr.String(), "Unknown option `-ui`.")
	}
}
