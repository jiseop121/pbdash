package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func runCLI(t *testing.T, want int, input string, args ...string) (string, string) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	code := Run(context.Background(), args, strings.NewReader(input), &out, &diagnostics)
	if code != want {
		t.Fatalf("exit=%d want %d, stdout=%q stderr=%q", code, want, out.String(), diagnostics.String())
	}
	return out.String(), diagnostics.String()
}

func machine(t *testing.T, want int, input string, args ...string) map[string]any {
	t.Helper()
	out, diag := runCLI(t, want, input, append([]string{"--json"}, args...)...)
	if want != 0 {
		out, diag = diag, out
	}
	var obj map[string]any
	if diag != "" || strings.Count(out, "\n") != 1 || json.Unmarshal([]byte(out), &obj) != nil || obj["schemaVersion"] != float64(1) || obj["ok"] != (want == 0) {
		t.Fatalf("invalid response %q on expected channel, %q on other", out, diag)
	}
	if want == 0 {
		if _, ok := obj["meta"]; !ok {
			t.Fatal("missing meta")
		}
	} else {
		e := obj["error"].(map[string]any)
		for _, key := range []string{"kind", "code", "message", "hint", "retryable"} {
			if _, ok := e[key]; !ok {
				t.Fatalf("missing error.%s", key)
			}
		}
	}
	return obj
}

func TestDirectSetupAndValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PBDASH_HOME", home)
	args := []string{"setup", "--db", "demo db", "--url", "https://example.org/pb", "--email", "admin@example.org", "--default", "--password-stdin"}
	for _, change := range []bool{true, false} {
		result := machine(t, 0, " secret \r\nignored", args...)
		if result["data"].(map[string]any)["changed"] != change {
			t.Fatalf("%v", result)
		}
	}
	before, _ := os.ReadFile(filepath.Join(home, "dbs.json"))
	for _, test := range []struct {
		args []string
		code string
	}{
		{args, "setup_conflict"},
		{[]string{"db", "remove", "--alias", "demo db", "EXTRA"}, "unexpected_argument"},
		{[]string{"db", "remove", "--alias=demo db", "--alias", "demo db"}, "duplicate_option"},
		{[]string{"api", "record", "--collection", "posts", "--id", "1", "--fields", ""}, "invalid_fields"},
	} {
		result := machine(t, 2, "secret", test.args...)
		if result["error"].(map[string]any)["code"] != test.code {
			t.Fatal(result)
		}
	}
	after, err := os.ReadFile(filepath.Join(home, "dbs.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("invalid command modified settings")
	}
}

func scriptFile(t *testing.T, text string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "script.txt")
	require.NoError(t, os.WriteFile(file, []byte(text), 0600))
	return file
}

func TestMachineModesAndScriptChannels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PBDASH_HOME", home)
	for _, args := range [][]string{nil, {"-ui"}, {"-c", "version"}, {"--jsonl", "anything"}, {"anything"}, {"help", "EXTRA"}, {"api", "records", "--view", "tui"}, {"api", "collections", "--format", "table"}} {
		machine(t, 2, "", args...)
	}
	for _, path := range []string{filepath.Join(home, "missing"), scriptFile(t, "\xff")} {
		out, diag := runCLI(t, 1, "", "--jsonl", path)
		require.Empty(t, out)
		require.True(t, json.Valid([]byte(diag)))
	}
	for _, script := range []string{"", "# comment\n\nquit\nversion", "exit\nversion"} {
		out, diag := runCLI(t, 0, "", "--jsonl", scriptFile(t, script))
		require.Empty(t, out+diag)
	}
	for _, cmd := range []string{`"db remove"`, "superuser add --password topsecret", "superuser update --db a --alias b --password-stdin", "--json version", "api records --collection posts --view tui", "-c version", "api records --collection posts --fields ''"} {
		out, diag := runCLI(t, 2, "", "--jsonl", scriptFile(t, "# first\n\npbdash version\n"+cmd+"\ndb add --alias new --url https://example.org\n"))
		require.Empty(t, diag)
		require.NotContains(t, out, "topsecret")
		lines := strings.Split(strings.TrimSpace(out), "\n")
		require.Len(t, lines, 2)
		for i, line := range lines {
			var obj map[string]any
			require.NoError(t, json.Unmarshal([]byte(line), &obj))
			require.Equal(t, float64(3+i), obj["line"])
			require.Equal(t, i == 0, obj["ok"])
		}
		require.NoFileExists(t, filepath.Join(home, "dbs.json"))
	}
	var diag bytes.Buffer
	code := Run(t.Context(), []string{"--jsonl", scriptFile(t, "version\nversion")}, strings.NewReader(""), failStream{}, &diag)
	require.Equal(t, 1, code)
	require.True(t, json.Valid(diag.Bytes()))
	require.Contains(t, diag.String(), "output_failed")
}

type failStream struct{}

func (failStream) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (failStream) Read([]byte) (int, error)  { panic("unexpected stdin access") }

func TestSetupRejectsBadInputsBeforeStdin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PBDASH_HOME", dir)
	for _, args := range [][]string{
		{"setup", "--db", "dev", "--url", "https://user:secret@example.org", "--email", "a@example.org", "--password-stdin"},
		{"setup", "--db", "dev", "--url", "https://example.org", "--email", "bad", "--password-stdin"},
		{"setup", "--db", "dev", "--url", "https://example.org", "--email", "a@example.org", "--password-stdin", "--db=dev"},
		{"superuser", "add", "--db", "dev", "--alias", "root", "--email", "a@example.org", "--password", "secret", "--password-stdin"},
		{"superuser", "add", "--db", "dev", "--alias", "root", "--email", "a@example.org", "--password", "--password-stdin"},
		{"superuser", "add", "--db", "dev", "--alias", "root", "--email", "a@example.org", "--password", "-password-stdin"},
	} {
		var diag bytes.Buffer
		code := Run(t.Context(), append([]string{"--json"}, args...), failStream{}, io.Discard, &diag)
		require.Equal(t, 2, code)
		require.NotContains(t, diag.String(), "secret")
	}
	require.NoFileExists(t, filepath.Join(dir, "dbs.json"))
}

func TestLocalChangesAndRedaction(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PBDASH_HOME", dir)
	machine(t, 2, "", "db", "add", "--alias", "dev", "--url", "https://example.org/path?secret=1")
	runCLI(t, 0, "", "-c", "db add --alias legacy --url https://user:secret@example.org/pb?token=secret#secret")
	out, _ := runCLI(t, 0, "", "--json", "db", "list")
	require.Contains(t, out, "https://example.org/pb")
	require.NotContains(t, out, "secret")
	machine(t, 0, "", "db", "add", "--alias", "dev", "--url", "https://example.org/pb")
	machine(t, 0, " pass \n", "superuser", "add", "--db", "dev", "--alias", "root", "--email", "a@example.org", "--password-stdin")
	machine(t, 0, "", "context", "save", "--db", "dev", "--superuser", "root")
	machine(t, 2, "", "db", "update", "--alias", "dev", "--url", "https://example.org/other")
	machine(t, 2, "", "db", "update", "--alias", "dev")
	machine(t, 2, "", "superuser", "update", "--db", "dev", "--alias", "root")
	machine(t, 0, "", "db", "update", "--alias", "dev", "--new-alias", "qa", "--url", "https://example.org/other", "--reuse-credentials")
	machine(t, 0, "new password\n", "superuser", "update", "--db", "qa", "--alias", "root", "--new-alias", "ops", "--password-stdin", "--email", "b@example.org")
	saved := machine(t, 0, "", "context", "show")["data"].([]any)
	require.Equal(t, []any{map[string]any{"source": "saved", "db_alias": "qa", "superuser_alias": "ops"}}, saved)
	out, _ = runCLI(t, 0, "", "--json", "superuser", "list", "--db", "qa")
	require.Contains(t, out, "b@example.org")
	require.NotContains(t, out, "password")
	machine(t, 0, "", "superuser", "remove", "--db", "qa", "--alias", "ops")
	machine(t, 0, "", "db", "remove", "--alias", "qa")
	require.Empty(t, machine(t, 0, "", "context", "show")["data"])
}

func TestJSONRequestBudgetsAndProjection(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(fmt.Sprint("legacy=", legacy), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PBDASH_HOME", dir)
			var auth, get atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == "POST" {
					auth.Add(1)
					if legacy && strings.Contains(r.URL.Path, "_superusers") {
						w.WriteHeader(404)
						fmt.Fprint(w, `{"status":404}`)
						return
					}
					fmt.Fprint(w, `{"token":"not-for-output"}`)
					return
				}
				get.Add(1)
				if r.URL.Query().Get("fields") != "title,id" || r.URL.Query().Get("filter") != "status = 'open'" {
					t.Errorf("unexpected query: %s", r.URL.RawQuery)
				}
				fmt.Fprint(w, `{"items":[{"id":9007199254740993,"title":{"nested":[null,true]},"other":"do-not-emit"},{"other":false}],"page":1,"totalItems":2}`)
			}))
			defer srv.Close()
			machine(t, 0, "secret\n", "setup", "--db", "dev", "--url", srv.URL, "--email", "a@example.org", "--password-stdin", "--default")
			args := []string{"api", "records", "--collection", "posts"}
			for _, bad := range []string{"", " ", ",", "id,,title", "*", "author.name", "title:excerpt(3)"} {
				e := machine(t, 2, "", append(args, "--fields", bad)...)["error"].(map[string]any)
				require.Equal(t, "invalid_fields", e["code"])
			}
			for _, bad := range []string{"config.lock", "config.pending", "dbs.json", "superusers.json", "context.json", "superusers.key"} {
				machine(t, 2, "", append(args, "--format", "csv", "--out", filepath.Join(dir, bad))...)
			}
			require.Zero(t, auth.Load())
			require.Zero(t, get.Load())
			n := int32(1)
			if legacy {
				n = 2
			}
			for range 10 {
				out, diag := runCLI(t, 0, "", "--json", "api", "records", "--collection", "posts", "--fields", " title,id,title ", "--filter", "status = 'open'")
				require.Empty(t, diag)
				require.Contains(t, out, `"id":9007199254740993`)
				require.Contains(t, out, `"nested":[null,true]`)
				require.Contains(t, out, `,{}]`)
				require.NotContains(t, out, "other")
			}
			require.Equal(t, n*10, auth.Swap(0))
			require.Equal(t, int32(10), get.Swap(0))
			script := "context use --db dev --superuser root\n" + strings.Repeat(`api records --collection posts --fields title,id --filter "status = 'open'"`+"\n", 10)
			out, diag := runCLI(t, 0, "", "--jsonl", scriptFile(t, script))
			require.Empty(t, diag)
			require.Equal(t, 10, strings.Count(out, "9007199254740993"))
			require.NotContains(t, out, "do-not-emit")
			require.Equal(t, n, auth.Load())
			require.Equal(t, int32(10), get.Load())
			require.NoError(t, os.WriteFile(filepath.Join(dir, "context.json"), []byte("{bad"), 0600))
			machine(t, 1, "", args...)
			obj := machine(t, 0, "", append(args, "--db", "dev", "--superuser", "root", "--fields", "title,id", "--filter", "status = 'open'")...)
			require.NotEmpty(t, obj["warnings"])
		})
	}
}

func TestHTTPFailureCodesAndSanitization(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
		retry  bool
	}{{401, "auth_failed", false}, {403, "forbidden", false}, {404, "not_found", false}, {429, "rate_limited", true}, {503, "server_unavailable", true}} {
		t.Run(tc.code, func(t *testing.T) {
			t.Setenv("PBDASH_HOME", t.TempDir())
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == "POST" {
					fmt.Fprint(w, `{"token":"hidden-token"}`)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"hidden-token secret-password"}`)
			}))
			defer server.Close()
			machine(t, 0, "secret-password", "setup", "--db", "dev", "--url", server.URL, "--email", "a@example.org", "--password-stdin", "--default")
			result := machine(t, 3, "", "api", "collections")
			failure := result["error"].(map[string]any)
			require.Equal(t, tc.code, failure["code"])
			require.Equal(t, tc.retry, failure["retryable"])
			require.NotContains(t, fmt.Sprint(result), "hidden-token")
			require.NotContains(t, fmt.Sprint(result), "secret-password")
		})
	}
}

func TestHTTPWaitDoesNotHoldConfigLock(t *testing.T) {
	t.Setenv("PBDASH_HOME", t.TempDir())
	waiting, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			fmt.Fprint(w, `{"token":"test-token"}`)
			return
		}
		close(waiting)
		<-release
		fmt.Fprint(w, `{"items":[]}`)
	}))
	defer server.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	machine(t, 0, "secret", "setup", "--db", "dev", "--url", server.URL, "--email", "a@example.org", "--password-stdin", "--default")
	done := make(chan int, 1)
	go func() {
		done <- Run(t.Context(), []string{"--json", "api", "collections"}, strings.NewReader(""), io.Discard, io.Discard)
	}()
	select {
	case <-waiting:
	case code := <-done:
		t.Fatalf("premature exit %d", code)
	case <-time.After(5 * time.Second):
		t.Fatal("no request")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	code := Run(ctx, []string{"--json", "db", "update", "--alias", "dev", "--new-alias", "qa"}, strings.NewReader(""), io.Discard, io.Discard)
	close(release)
	require.Zero(t, code)
	require.Zero(t, <-done)
}

func TestJSONHelpAndTargetRules(t *testing.T) {
	t.Setenv("PBDASH_HOME", t.TempDir())
	result := machine(t, 0, "", "help")
	paths := map[string]map[string]any{}
	for _, raw := range result["data"].(map[string]any)["commands"].([]any) {
		command := raw.(map[string]any)
		paths[command["path"].(string)] = command
		for _, field := range []string{"options", "direct", "batch", "localMutation", "result"} {
			require.Contains(t, command, field)
		}
		for _, rawOption := range command["options"].([]any) {
			opt := rawOption.(map[string]any)
			for _, field := range []string{"name", "type", "required", "repeatable", "default", "batch"} {
				require.Contains(t, opt, field)
			}
		}
	}
	require.Equal(t, false, paths["setup"]["batch"])
	require.Equal(t, true, paths["db update"]["localMutation"])
	require.Equal(t, "list", paths["api records"]["result"])
	require.Equal(t, "missing_target", machine(t, 2, "", "api", "collections")["error"].(map[string]any)["code"])
}

func TestDuplicateModeCannotReplaceCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PBDASH_HOME", dir)
	runCLI(t, 0, "", "db", "add", "--alias", "dev", "--url", "http://localhost")
	for _, args := range [][]string{{"-c", "version", "-c", "db remove --alias dev"}, {"--help", "-c", "db remove --alias dev"}, {"-repl", "-repl"}} {
		runCLI(t, 2, "", args...)
	}
	require.Len(t, machine(t, 0, "", "db", "list")["data"], 1)
}

func TestExportCannotReplaceConfigurationViaSymlink(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "settings")
	require.NoError(t, os.MkdirAll(filepath.Join(home, "sub"), 0700))
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(home, "sub"), link); err != nil {
		t.Skip("symlinks unavailable")
	}
	t.Setenv("PBDASH_HOME", home)
	target := link + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "config.lock"
	failure := machine(t, 2, "", "api", "collections", "--format", "csv", "--out", target)["error"].(map[string]any)
	require.Equal(t, "invalid_output", failure["code"])
}

func TestRepeatedUpdatesPreserveFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PBDASH_HOME", dir)
	t.Setenv("PBDASH_SUPERUSER_KEY_B64", "")
	machine(t, 0, "initial\n", "setup", "--db", "dev", "--url", "https://example.org", "--email", "a@example.org", "--password-stdin", "--default")
	for _, tc := range []struct {
		input   string
		args    []string
		changed bool
	}{
		{"", []string{"db", "update", "--alias", "dev", "--url", "https://example.org"}, false},
		{"", []string{"db", "update", "--alias", "dev", "--new-alias", "dev"}, false},
		{"", []string{"superuser", "update", "--db", "DEV", "--alias", "root", "--email", "a@example.org"}, false},
		{"initial\n", []string{"superuser", "update", "--db", "dev", "--alias", "root", "--password-stdin"}, false},
		{"new\n", []string{"superuser", "update", "--db", "dev", "--alias", "root", "--password-stdin"}, true},
		{"new\n", []string{"superuser", "update", "--db", "dev", "--alias", "root", "--password-stdin"}, false},
		{"", []string{"db", "update", "--alias", "dev", "--new-alias", "qa"}, true},
		{"", []string{"superuser", "update", "--db", "qa", "--alias", "root", "--email", "b@example.org"}, true},
	} {
		before := map[string]os.FileInfo{}
		for _, file := range []string{"dbs.json", "superusers.json", "superusers.key", "context.json"} {
			path := filepath.Join(dir, file)
			info, err := os.Stat(path)
			require.NoError(t, err)
			before[path] = info
		}
		result := machine(t, 0, tc.input, tc.args...)
		require.Equal(t, tc.changed, result["data"].(map[string]any)["changed"], "%v", tc.args)
		replaced := false
		for path, old := range before {
			info, err := os.Stat(path)
			require.NoError(t, err)
			replaced = replaced || !os.SameFile(old, info)
		}
		require.Equal(t, tc.changed, replaced, "%v", tc.args)
	}
}

func TestInvalidPortHasNoSideEffects(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PBDASH_HOME", dir)
	for _, args := range [][]string{
		{"setup", "--db", "dev", "--url", "http://localhost:99999", "--email", "a@example.org", "--password-stdin", "--default"},
		{"db", "add", "--alias", "dev", "--url", "http://localhost:65536"},
		{"db", "update", "--alias", "dev", "--url", "http://localhost:0"},
	} {
		var diagnostics bytes.Buffer
		require.Equal(t, 2, Run(t.Context(), append([]string{"--json"}, args...), failStream{}, io.Discard, &diagnostics))
		require.Contains(t, diagnostics.String(), "65535")
	}
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, files)
}
