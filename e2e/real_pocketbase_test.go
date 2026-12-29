//go:build e2e

package e2e

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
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

	setup := func(t *testing.T, cli testCLI, pass string, changed bool) {
		t.Helper()
		result := cli.json(t, 0, pass+"\n", "setup", "--db", "local", "--url", baseURL, "--email", email, "--password-stdin", "--default")
		var data struct{ Changed *bool }
		require.NoError(t, json.Unmarshal(result.Data, &data))
		require.Equal(t, &changed, data.Changed)
	}
	t.Run("distinct Unicode database and account aliases", func(t *testing.T) {
		cli := isolated(t)
		for _, db := range []string{"i", "İ"} {
			for _, su := range []string{"i", "İ"} {
				cli.json(t, 0, password+"\n", "setup", "--db", db, "--url", baseURL, "--superuser", su, "--email", email, "--password-stdin")
			}
		}
		for _, db := range []string{"I", "İ"} {
			for _, su := range []string{"I", "İ"} {
				result := cli.json(t, 0, "", "api", "record", "--collection", "posts", "--id", firstID, "--fields", "title", "--db", db, "--superuser", su)
				require.JSONEq(t, `{"title":"Alpha"}`, string(result.Data))
			}
		}
	})
	t.Run("read new setup with the previous binary", func(t *testing.T) {
		baseline := os.Getenv("PBDASH_BASELINE_BIN")
		if baseline == "" {
			t.Skip("set PBDASH_BASELINE_BIN or run scripts/test_compat.sh with POCKETBASE_BIN")
		}
		cli := isolated(t)
		setup(t, cli, password, true)
		old, err := filepath.Abs(baseline)
		require.NoError(t, err)
		cli.bin = old
		require.Contains(t, cli.run(t, 0, "", "-c", "db list"), "local")
		require.Contains(t, cli.run(t, 0, "", "-c", "superuser list --db local"), email)
		require.Contains(t, cli.run(t, 0, "", "-c", "api record --collection posts --id "+firstID), "Alpha")
	})
	t.Run("setup and independent queries", func(t *testing.T) {
		cli := isolated(t)
		setup(t, cli, password, true)
		paths := []string{"dbs.json", "superusers.json", "superusers.key", "context.json"}
		before := make(map[string]os.FileInfo)
		for _, name := range paths {
			info, err := os.Stat(filepath.Join(cli.home, name))
			require.NoError(t, err)
			before[name] = info
		}
		setup(t, cli, password, false)
		db := cli.json(t, 0, "", "db", "update", "--alias", "local", "--url", baseURL)
		assert.JSONEq(t, `{"db":"local","changed":false}`, string(db.Data))
		user := cli.json(t, 0, password+"\n", "superuser", "update", "--db", "local", "--alias", "root", "--email", email, "--password-stdin")
		assert.JSONEq(t, `{"db":"local","superuser":"root","changed":false}`, string(user.Data))
		for name, info := range before {
			after, err := os.Stat(filepath.Join(cli.home, name))
			require.NoError(t, err)
			assert.True(t, os.SameFile(info, after), "replaced %s", name)
			assert.Equal(t, info.ModTime(), after.ModTime(), "rewrote %s", name)
		}

		result := cli.json(t, 0, "", "api", "collections", "--page", "1", "--per-page", "100")
		var collections []struct{ Name string }
		require.NoError(t, json.Unmarshal(result.Data, &collections))
		assert.Contains(t, collections, struct{ Name string }{"posts"})
		assert.JSONEq(t, fmt.Sprintf(`{"page":1,"perPage":100,"totalItems":%d,"totalPages":1}`, len(collections)), string(result.Meta))

		result = cli.json(t, 0, "", "api", "collection", "--name", "posts")
		var collection struct {
			Name           string
			Fields, Schema []struct{ Name string }
		}
		require.NoError(t, json.Unmarshal(result.Data, &collection))
		assert.Equal(t, "posts", collection.Name)
		assert.Contains(t, append(collection.Fields, collection.Schema...), struct{ Name string }{"title"})

		result = cli.json(t, 0, "", "api", "records", "--collection", "posts", "--filter", "status = 'open'", "--sort=-score", "--page", "2", "--per-page", "1", "--fields", " title,id,title ")
		assert.JSONEq(t, `[{"id":"`+firstID+`","title":"Alpha"}]`, string(result.Data))
		assert.JSONEq(t, `{"page":2,"perPage":1,"totalItems":2,"totalPages":2}`, string(result.Meta))
		result = cli.json(t, 0, "", "api", "records", "--collection", "posts", "--filter", "score < 0")
		assert.JSONEq(t, "[]", string(result.Data))

		result = cli.json(t, 0, "", "api", "record", "--collection", "posts", "--id", firstID, "--fields", "active,score,details")
		assert.JSONEq(t, `{"active":true,"score":10,"details":{"tags":["sample"],"note":null}}`, string(result.Data))
		assert.JSONEq(t, "null", string(result.Meta))
		table := cli.run(t, 0, "", "api", "record", "--collection", "posts", "--id", firstID, "--fields", "title")
		assert.Contains(t, table, "Alpha")
		assert.NotContains(t, table, firstID)
	})

	t.Run("projected exports", func(t *testing.T) {
		cli := isolated(t)
		setup(t, cli, password, true)
		for _, tc := range []struct{ format, content string }{
			{"csv", "title\nBeta\nAlpha\n"},
			{"markdown", "| title |\n| --- |\n| Beta |\n| Alpha |\n"},
		} {
			path := filepath.Join(t.TempDir(), "export."+tc.format)
			result := cli.json(t, 0, "", "api", "records", "--collection", "posts", "--filter", "status = 'open'", "--sort=-score", "--fields", "title", "--format", tc.format, "--out", path)
			assert.JSONEq(t, fmt.Sprintf(`{"format":%q,"path":%q,"rows":2}`, tc.format, path), string(result.Data))
			assert.Equal(t, tc.content, readFile(t, path))
		}
	})

	t.Run("JSONL stops at the first error", func(t *testing.T) {
		cli := isolated(t)
		setup(t, cli, password, true)
		script := writeScript(t, `# pages
api records --collection posts --fields title --sort=-score --per-page 1 --filter "status = 'open'"

api record --collection posts --id `+firstID+` --fields score,active
api record --collection posts --id post00000000009
api collections
`)
		out := cli.run(t, 3, "", "--jsonl", script)
		require.True(t, strings.HasSuffix(out, "\n"))
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		require.Len(t, lines, 3)
		first := parseResult(t, lines[0], true)
		assert.Equal(t, 2, first.Line)
		assert.JSONEq(t, `[{"title":"Beta"}]`, string(first.Data))
		second := parseResult(t, lines[1], true)
		assert.Equal(t, 4, second.Line)
		assert.JSONEq(t, `{"score":10,"active":true}`, string(second.Data))
		last := parseResult(t, lines[2], false)
		assert.Equal(t, 5, last.Line)
		assert.Equal(t, "not_found", last.Error.Code)
	})

	t.Run("credentials checked on first query", func(t *testing.T) {
		cli := isolated(t)
		setup(t, cli, "incorrect-password", true)
		result := cli.json(t, 3, "", "api", "collections")
		assert.Equal(t, "auth_failed", result.Error.Code)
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

type response struct {
	SchemaVersion, Line int
	OK                  *bool
	Data, Meta          json.RawMessage
	Error               struct {
		Kind, Code string
		Retryable  *bool
	}
}

func (cli testCLI) json(t *testing.T, code int, stdin string, args ...string) response {
	t.Helper()
	output := cli.run(t, code, stdin, append([]string{"--json"}, args...)...)
	require.True(t, strings.HasSuffix(output, "\n"))
	return parseResult(t, output, code == 0)
}

func parseResult(t *testing.T, line string, ok bool) response {
	t.Helper()
	var got response
	require.NoError(t, json.Unmarshal([]byte(line), &got))
	require.Equal(t, 1, got.SchemaVersion)
	require.Equal(t, &ok, got.OK)
	if !ok {
		assert.Equal(t, "external", got.Error.Kind)
		require.NotNil(t, got.Error.Retryable)
		assert.False(t, *got.Error.Retryable)
	}
	return got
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
