//go:build integration

package e2e

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These cases need the real CLI process and a server that can deliberately
// ignore fields, send malformed data or redirect authentication.
func TestAutomationContracts(t *testing.T) {
	bin := cliBinary(t)
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	run := func(t *testing.T, code int, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "PBDASH_HOME="+home, "PBDASH_SUPERUSER_KEY_B64=")
		cmd.Stdin = strings.NewReader("local-only\n")
		var out, diag bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &diag
		err := cmd.Run()
		if code == 0 {
			require.NoError(t, err, "%s", diag.String())
		} else {
			var exit *exec.ExitError
			require.ErrorAs(t, err, &exit)
			require.Equal(t, code, exit.ExitCode(), "%s %s", out.String(), diag.String())
		}
		if code != 0 && args[0] != "--jsonl" {
			require.Empty(t, out.String())
			return diag.String()
		}
		require.Empty(t, diag.String())
		return out.String()
	}
	var logins, gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			logins.Add(1)
			if strings.HasPrefix(r.URL.Path, "/redirect/") {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			fmt.Fprint(w, `{"token":"temp"}`)
			return
		}
		gets.Add(1)
		const row = `{"id":"unrequested-id","title":"visible","private":"unrequested-value"}`
		switch r.URL.Path {
		case "/a/api/collections":
			http.Redirect(w, r, "/b/api/collections", http.StatusFound)
		case "/b/api/collections":
			fmt.Fprint(w, `{"items":[]}`)
		case "/api/collections/posts/records":
			fmt.Fprint(w, `{"items":[`+row+`]}`)
		case "/api/collections/posts/records/r1":
			fmt.Fprint(w, row)
		case "/api/collections/broken/records":
			fmt.Fprint(w, `{"items":[`+row+`,null]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	setup := func(t *testing.T, alias, url string, code int) string {
		t.Helper()
		return run(t, code, "--json", "setup", "--db", alias, "--url", url, "--email", "bot@example.org", "--password-stdin", "--default")
	}
	setup(t, "dev", srv.URL, 0)
	for _, kind := range []string{"records", "record"} {
		for _, format := range []string{"table", "csv", "markdown", "json", "jsonl"} {
			t.Run(kind+"/"+format, func(t *testing.T) {
				args := []string{"api", kind, "--collection", "posts", "--fields", "title,title"}
				if kind == "record" {
					args = append(args, "--id", "r1")
				}
				var output string
				switch format {
				case "csv", "markdown":
					file := filepath.Join(dir, "result."+format)
					run(t, 0, append(args, "--format", format, "--out", file)...)
					data, err := os.ReadFile(file)
					require.NoError(t, err)
					output = string(data)
				case "jsonl":
					script := filepath.Join(dir, "batch")
					require.NoError(t, os.WriteFile(script, []byte(strings.Join(args, " ")), 0600))
					output = run(t, 0, "--jsonl", script)
				case "json":
					output = run(t, 0, append([]string{"--json"}, args...)...)
				default:
					output = run(t, 0, args...)
				}
				assert.Contains(t, output, "visible")
				assert.NotContains(t, output, "unrequested")
				assert.NotContains(t, strings.ToLower(output), "private")
			})
		}
	}
	t.Run("invalid list preserves export and stops batch", func(t *testing.T) {
		file := filepath.Join(dir, "existing.csv")
		require.NoError(t, os.WriteFile(file, []byte("original"), 0600))
		script := filepath.Join(dir, "broken")
		require.NoError(t, os.WriteFile(script, []byte("api records --collection broken --format csv --out existing.csv\ncontext unsave\n"), 0600))
		out := run(t, 3, "--jsonl", script)
		require.Contains(t, out, `"code":"invalid_response"`)
		require.Equal(t, 1, strings.Count(out, "\n"))
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		require.Equal(t, "original", string(data))
		require.FileExists(t, filepath.Join(home, "context.json"))
	})
	t.Run("unchanged updates keep the session", func(t *testing.T) {
		setup(t, "dev", srv.URL, 0)
		logins.Store(0)
		gets.Store(0)
		script := filepath.Join(dir, "repeat")
		text := "api records --collection posts\ndb update --alias dev --url " + srv.URL + "\nsuperuser update --db dev --alias root --email bot@example.org\napi records --collection posts\n"
		require.NoError(t, os.WriteFile(script, []byte(text), 0600))
		out := run(t, 0, "--jsonl", script)
		require.Equal(t, 2, strings.Count(out, `"changed":false`))
		require.EqualValues(t, 1, logins.Load())
		require.EqualValues(t, 2, gets.Load())
	})
	t.Run("credentialed GET cannot cross mounts", func(t *testing.T) {
		setup(t, "tenant", srv.URL+"/a", 0)
		logins.Store(0)
		gets.Store(0)
		run(t, 3, "--json", "api", "collections")
		require.EqualValues(t, 1, logins.Load())
		require.EqualValues(t, 1, gets.Load())
	})
	t.Run("auth redirect is terminal", func(t *testing.T) {
		setup(t, "proxy", srv.URL+"/redirect", 0)
		logins.Store(0)
		gets.Store(0)
		run(t, 3, "--json", "api", "collections")
		require.EqualValues(t, 1, logins.Load())
		require.Zero(t, gets.Load())
	})
	t.Run("partial restore never sends credentials", func(t *testing.T) {
		setup(t, "dev", srv.URL, 0)
		logins.Store(0)
		gets.Store(0)
		path := filepath.Join(home, "dbs.json")
		require.NoError(t, os.Truncate(path, 0))
		for _, missing := range []bool{false, true} {
			if missing {
				require.NoError(t, os.Remove(path))
			}
			for _, out := range []string{
				run(t, 1, "--json", "db", "list"),
				run(t, 1, "--json", "db", "add", "--alias", "dev", "--url", srv.URL+"/other"),
				setup(t, "dev", srv.URL+"/other", 1),
				run(t, 1, "--json", "api", "collections"),
			} {
				require.Contains(t, out, `"code":"config_recovery_required"`)
			}
			require.Zero(t, logins.Load())
			require.Zero(t, gets.Load())
		}
	})
}
